package athena

import (
	"fmt"
	"strings"
	"time"

	"github.com/grafana/athena-datasource/pkg/athena/api"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/gtime"
	"github.com/grafana/grafana-plugin-sdk-go/data/sqlutil"
	"github.com/grafana/sqlds/v5"
	"github.com/pkg/errors"
	"github.com/viant/toolbox"
)

const (
	timestampFormat   = "'yyyy-MM-dd HH:mm:ss'"
	goTimestampFormat = "2006-01-02 15:04:05"
)

func parseTime(target, format string) string {
	switch format {
	case "":
		return target
	case timestampFormat:
		return fmt.Sprintf("TIMESTAMP %s", target)
	default:
		return fmt.Sprintf("parse_datetime(%s,%s)", target, format)
	}
}

// parseTimeDuckDB uses strftime patterns.
func parseTimeDuckDB(target, format string) string {
	if format != "" && format != timestampFormat {
		return fmt.Sprintf("strptime(%s,%s)", target, format)
	}
	return parseTime(target, format)
}

// dialect holds engine specific pieces of the macro expansions.
type dialect struct {
	parseTime  func(target, format string) string
	timeGroup  string // args: time expression, interval seconds, interval seconds
	epochGroup string // args: epoch expression, interval seconds, interval seconds
}

var (
	trino = dialect{
		parseTime:  parseTime,
		timeGroup:  "FROM_UNIXTIME(FLOOR(TO_UNIXTIME(%s)/%v)*%v)",
		epochGroup: "FROM_UNIXTIME(FLOOR(%s/%v)*%v)",
	}
	duckdb = dialect{
		parseTime:  parseTimeDuckDB,
		timeGroup:  "to_timestamp(floor(epoch(%s)/%v)*%v)",
		epochGroup: "to_timestamp(floor(%s/%v)*%v)",
	}
)

func (d dialect) parseTimeGroup(query *sqlutil.Query, args []string) (time.Duration, string, error) {
	if len(args) < 2 {
		return 0, "", backend.DownstreamError(errors.WithMessagef(sqlutil.ErrorBadArgumentCount, "macro $__timeGroup needs time column and interval"))
	}

	interval, err := gtime.ParseInterval(strings.Trim(args[1], `'`))
	if err != nil {
		return 0, "", errors.WithMessagef(err, "error parsing interval %v", args[1])
	}

	timeVar := args[0]
	if len(args) == 3 {
		timeVar = d.parseTime(args[0], args[2])
	}

	return interval, timeVar, nil
}

func (d dialect) macroTimeGroup(query *sqlutil.Query, args []string) (string, error) {
	interval, timeVar, err := d.parseTimeGroup(query, args)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(d.timeGroup, timeVar, interval.Seconds(), interval.Seconds()), nil
}

func (d dialect) macroUnixEpochGroup(query *sqlutil.Query, args []string) (string, error) {
	interval, timeVar, err := d.parseTimeGroup(query, args)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(d.epochGroup, timeVar, interval.Seconds(), interval.Seconds()), nil
}

func (d dialect) macroParseTime(query *sqlutil.Query, args []string) (string, error) {
	if len(args) < 1 {
		return "", backend.DownstreamError(errors.WithMessagef(sqlutil.ErrorBadArgumentCount, "expected at least one argument"))
	}

	var (
		column     = args[0]
		timeFormat = timestampFormat
	)

	if len(args) == 2 {
		timeFormat = args[1]
	}

	return d.parseTime(column, timeFormat), nil
}

func (d dialect) macroTimeFilter(query *sqlutil.Query, args []string) (string, error) {
	if len(args) < 1 {
		return "", backend.DownstreamError(errors.WithMessagef(sqlutil.ErrorBadArgumentCount, "expected at least one argument"))
	}

	var (
		column     = args[0]
		timeFormat = ""
		from       = query.TimeRange.From.UTC().Format(goTimestampFormat)
		to         = query.TimeRange.To.UTC().Format(goTimestampFormat)
	)

	if len(args) > 1 {
		timeFormat = args[1]
	}
	timeVar := d.parseTime(column, timeFormat)

	return fmt.Sprintf("%s BETWEEN TIMESTAMP '%s' AND TIMESTAMP '%s'", timeVar, from, to), nil
}

func macroUnixEpochFilter(query *sqlutil.Query, args []string) (string, error) {
	if len(args) != 1 {
		return "", backend.DownstreamError(errors.WithMessagef(sqlutil.ErrorBadArgumentCount, "expected one argument"))
	}

	var (
		column = args[0]
		from   = query.TimeRange.From.UTC().Unix()
		to     = query.TimeRange.To.UTC().Unix()
	)

	return fmt.Sprintf("%s BETWEEN %d AND %d", column, from, to), nil
}

func macroTimeFrom(query *sqlutil.Query, args []string) (string, error) {
	return fmt.Sprintf("TIMESTAMP '%s'", query.TimeRange.From.UTC().Format(goTimestampFormat)), nil

}

func macroRawTimeFrom(query *sqlutil.Query, args []string) (string, error) {
	format := timestampFormat
	if len(args) == 1 && args[0] != "" {
		format = args[0]
	}
	timeLayout := toolbox.DateFormatToLayout(format)
	return query.TimeRange.From.UTC().Format(timeLayout), nil
}

func macroTimeTo(query *sqlutil.Query, args []string) (string, error) {
	return fmt.Sprintf("TIMESTAMP '%s'", query.TimeRange.To.UTC().Format(goTimestampFormat)), nil
}

func macroRawTimeTo(query *sqlutil.Query, args []string) (string, error) {
	format := timestampFormat
	if len(args) == 1 && args[0] != "" {
		format = args[0]
	}
	timeLayout := toolbox.DateFormatToLayout(format)
	return query.TimeRange.To.UTC().Format(timeLayout), nil
}

func macroDateFilter(query *sqlutil.Query, args []string) (string, error) {
	if len(args) != 1 {
		return "", backend.DownstreamError(errors.WithMessagef(sqlutil.ErrorBadArgumentCount, "expected 1 argument, received %d", len(args)))
	}

	var (
		column = args[0]
		from   = query.TimeRange.From.UTC().Format("2006-01-02")
		to     = query.TimeRange.To.UTC().Format("2006-01-02")
	)

	return fmt.Sprintf("%s BETWEEN date '%s' AND date '%s'", column, from, to), nil
}

func macrosFor(d dialect) sqlds.Macros {
	return sqlds.Macros{
		"dateFilter":      macroDateFilter,
		"parseTime":       d.macroParseTime,
		"unixEpochFilter": macroUnixEpochFilter,
		"timeFilter":      d.macroTimeFilter,
		"rawTimeFrom":     macroRawTimeFrom,
		"timeFrom":        macroTimeFrom,
		"timeGroup":       d.macroTimeGroup,
		"unixEpochGroup":  d.macroUnixEpochGroup,
		"rawTimeTo":       macroRawTimeTo,
		"timeTo":          macroTimeTo,
	}
}

var (
	macrosAthenaV3 = macrosFor(trino)
	macrosDuckDB   = macrosFor(duckdb)
)

func (s *AthenaDatasource) Macros() sqlds.Macros {
	version := s.engineVersion.Load()
	if version == nil {
		backend.Logger.Error("effective engine version is unknown")
		return nil
	}
	switch *version {
	case api.EffectiveEngineVersionAthenaV3:
		return macrosAthenaV3
	case api.EffectiveEngineVersionDuckDB:
		return macrosDuckDB
	default:
		backend.Logger.Error("unsupported effective engine version", "version", *version)
		return nil
	}
}
