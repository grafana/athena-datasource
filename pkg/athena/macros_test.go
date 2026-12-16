package athena

import (
	"context"
	"testing"
	"time"

	"github.com/grafana/athena-datasource/pkg/athena/api"
	athenaclientmock "github.com/grafana/athena-datasource/pkg/athena/api/mock"
	"github.com/grafana/athena-datasource/pkg/athena/models"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data/sqlutil"
	"github.com/pkg/errors"
)

func Test_macrosAthenaV3(t *testing.T) {
	tests := []struct {
		description string
		macro       string
		query       *sqlutil.Query
		args        []string
		expected    string
		expectedErr error
	}{
		{
			"time group",
			"timeGroup",
			&sqlutil.Query{},
			[]string{"starttime", "'1m'"},
			`FROM_UNIXTIME(FLOOR(TO_UNIXTIME(starttime)/60)*60)`,
			nil,
		},
		{
			"time group parsing time",
			"timeGroup",
			&sqlutil.Query{},
			[]string{"starttime", "'1m'", "'yyyy-MM-dd HH:mm:ss'"},
			`FROM_UNIXTIME(FLOOR(TO_UNIXTIME(TIMESTAMP starttime)/60)*60)`,
			nil,
		},
		{
			"time group parsing custom time",
			"timeGroup",
			&sqlutil.Query{},
			[]string{"starttime", "'1m'", "'yyyy-MM-dd'T'HH:mm:ss''Z'"},
			`FROM_UNIXTIME(FLOOR(TO_UNIXTIME(parse_datetime(starttime,'yyyy-MM-dd'T'HH:mm:ss''Z'))/60)*60)`,
			nil,
		},
		{
			"wrong args for time group",
			"timeGroup",
			&sqlutil.Query{},
			[]string{},
			"",
			sqlutil.ErrorBadArgumentCount,
		},
		{
			"parse time",
			"parseTime",
			&sqlutil.Query{},
			[]string{"starttime", "'yyyy-MM-dd HH:mm:ss'"},
			`TIMESTAMP starttime`,
			nil,
		},
		{
			"time filter without format",
			"timeFilter",
			&sqlutil.Query{
				TimeRange: backend.TimeRange{
					From: time.Date(2021, 6, 23, 0, 0, 0, 0, &time.Location{}),
					To:   time.Date(2021, 6, 23, 1, 0, 0, 0, &time.Location{}),
				},
			},
			[]string{"starttime"},
			`starttime BETWEEN TIMESTAMP '2021-06-23 00:00:00' AND TIMESTAMP '2021-06-23 01:00:00'`,
			nil,
		},
		{
			"time filter converts non-UTC time range to UTC",
			"timeFilter",
			&sqlutil.Query{
				TimeRange: backend.TimeRange{
					From: time.Date(2021, 6, 23, 2, 0, 0, 0, time.FixedZone("UTC+2", 2*60*60)),
					To:   time.Date(2021, 6, 23, 3, 0, 0, 0, time.FixedZone("UTC+2", 2*60*60)),
				},
			},
			[]string{"starttime"},
			`starttime BETWEEN TIMESTAMP '2021-06-23 00:00:00' AND TIMESTAMP '2021-06-23 01:00:00'`,
			nil,
		},
		{
			"time filter with default format",
			"timeFilter",
			&sqlutil.Query{
				TimeRange: backend.TimeRange{
					From: time.Date(2021, 6, 23, 0, 0, 0, 0, &time.Location{}),
					To:   time.Date(2021, 6, 23, 1, 0, 0, 0, &time.Location{}),
				},
			},
			[]string{"starttime", "'yyyy-MM-dd HH:mm:ss'"},
			`TIMESTAMP starttime BETWEEN TIMESTAMP '2021-06-23 00:00:00' AND TIMESTAMP '2021-06-23 01:00:00'`,
			nil,
		},
		{
			"time filter with a custom format",
			"timeFilter",
			&sqlutil.Query{
				TimeRange: backend.TimeRange{
					From: time.Date(2021, 6, 23, 0, 0, 0, 0, &time.Location{}),
					To:   time.Date(2021, 6, 23, 1, 0, 0, 0, &time.Location{}),
				},
			},
			[]string{"starttime", "'yyyy-MM-dd''T''HH:mm:ss''+0000'"},
			`parse_datetime(starttime,'yyyy-MM-dd''T''HH:mm:ss''+0000') BETWEEN TIMESTAMP '2021-06-23 00:00:00' AND TIMESTAMP '2021-06-23 01:00:00'`,
			nil,
		},
		{
			"wrong args for time filter",
			"timeFilter",
			&sqlutil.Query{},
			[]string{},
			"",
			sqlutil.ErrorBadArgumentCount,
		},
		{
			"raw time from",
			"rawTimeFrom",
			&sqlutil.Query{
				TimeRange: backend.TimeRange{
					From: time.Date(2021, 6, 23, 0, 0, 0, 0, &time.Location{}),
					To:   time.Date(2021, 6, 23, 1, 0, 0, 0, &time.Location{}),
				},
			},
			[]string{"'yyyy/MM/dd/HH/mm/ss'"},
			`'2021/06/23/00/00/00'`,
			nil,
		},
		{
			"time from filter",
			"timeFrom",
			&sqlutil.Query{
				TimeRange: backend.TimeRange{
					From: time.Date(2021, 6, 23, 0, 0, 0, 0, &time.Location{}),
					To:   time.Date(2021, 6, 23, 1, 0, 0, 0, &time.Location{}),
				},
			},
			[]string{},
			`TIMESTAMP '2021-06-23 00:00:00'`,
			nil,
		},
		{
			"raw time to",
			"rawTimeTo",
			&sqlutil.Query{
				TimeRange: backend.TimeRange{
					From: time.Date(2021, 6, 23, 0, 0, 0, 0, &time.Location{}),
					To:   time.Date(2021, 6, 23, 1, 0, 0, 0, &time.Location{}),
				},
			},
			[]string{"'yyyy/MM/dd/HH/mm/ss'"},
			`'2021/06/23/01/00/00'`,
			nil,
		},
		{
			"time to filter",
			"timeTo",
			&sqlutil.Query{
				TimeRange: backend.TimeRange{
					From: time.Date(2021, 6, 23, 0, 0, 0, 0, &time.Location{}),
					To:   time.Date(2021, 6, 23, 1, 0, 0, 0, &time.Location{}),
				},
			},
			[]string{},
			`TIMESTAMP '2021-06-23 01:00:00'`,
			nil,
		},
		{
			"unix time filter",
			"unixEpochFilter",
			&sqlutil.Query{
				TimeRange: backend.TimeRange{
					From: time.Date(2021, 6, 23, 0, 0, 0, 0, &time.Location{}),
					To:   time.Date(2021, 6, 23, 1, 0, 0, 0, &time.Location{}),
				},
			},
			[]string{"time"},
			`time BETWEEN 1624406400 AND 1624410000`,
			nil,
		},
		{
			"unix time group filter",
			"unixEpochGroup",
			&sqlutil.Query{
				TimeRange: backend.TimeRange{
					From: time.Date(2021, 6, 23, 0, 0, 0, 0, &time.Location{}),
					To:   time.Date(2021, 6, 23, 1, 0, 0, 0, &time.Location{}),
				},
			},
			[]string{"time", "5m"},
			`FROM_UNIXTIME(FLOOR(time/300)*300)`,
			nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			res, err := macrosAthenaV3[tt.macro](tt.query, tt.args)
			if (err != nil || tt.expectedErr != nil) && !errors.Is(err, tt.expectedErr) {
				t.Errorf("unexpected error %v, expecting %v", err, tt.expectedErr)
			}
			if res != tt.expected {
				t.Errorf("unexpected result %v, expecting %v", res, tt.expected)
			}
		})
	}
}

func Test_macrosDuckDB(t *testing.T) {
	timeRange := backend.TimeRange{
		From: time.Date(2021, 6, 23, 0, 0, 0, 0, &time.Location{}),
		To:   time.Date(2021, 6, 23, 1, 0, 0, 0, &time.Location{}),
	}
	tests := []struct {
		description string
		macro       string
		query       *sqlutil.Query
		args        []string
		expected    string
	}{
		{
			"time group",
			"timeGroup",
			&sqlutil.Query{},
			[]string{"starttime", "'1m'"},
			`to_timestamp(floor(epoch(starttime)/60)*60)`,
		},
		{
			"time group parsing custom time",
			"timeGroup",
			&sqlutil.Query{},
			[]string{"starttime", "'1m'", "'%Y-%m-%dT%H:%M:%SZ'"},
			`to_timestamp(floor(epoch(strptime(starttime,'%Y-%m-%dT%H:%M:%SZ'))/60)*60)`,
		},
		{
			"time filter with a custom format",
			"timeFilter",
			&sqlutil.Query{TimeRange: timeRange},
			[]string{"starttime", "'%Y-%m-%dT%H:%M:%S.%gZ'"},
			`strptime(starttime,'%Y-%m-%dT%H:%M:%S.%gZ') BETWEEN TIMESTAMP '2021-06-23 00:00:00' AND TIMESTAMP '2021-06-23 01:00:00'`,
		},
		{
			"unix time group filter",
			"unixEpochGroup",
			&sqlutil.Query{TimeRange: timeRange},
			[]string{"time", "5m"},
			`to_timestamp(floor(time/300)*300)`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			res, err := macrosDuckDB[tt.macro](tt.query, tt.args)
			if err != nil {
				t.Fatalf("unexpected error %v", err)
			}
			if res != tt.expected {
				t.Errorf("unexpected result %v, expecting %v", res, tt.expected)
			}
		})
	}
}

func Test_Macros_selectsDialect(t *testing.T) {
	ds := New()
	if got := ds.Macros(); got != nil {
		t.Errorf("unknown engine should not select macros")
	}
	athenaV3 := api.EffectiveEngineVersionAthenaV3
	ds.engineVersion.Store(&athenaV3)
	if got, _ := ds.Macros()["timeGroup"](&sqlutil.Query{}, []string{"t", "'1m'"}); got != `FROM_UNIXTIME(FLOOR(TO_UNIXTIME(t)/60)*60)` {
		t.Errorf("Athena v3 should use the Trino dialect, got %s", got)
	}
	duckDB := api.EffectiveEngineVersionDuckDB
	ds.engineVersion.Store(&duckDB)
	if got, _ := ds.Macros()["timeGroup"](&sqlutil.Query{}, []string{"t", "'1m'"}); got != `to_timestamp(floor(epoch(t)/60)*60)` {
		t.Errorf("DuckDB should use the DuckDB dialect, got %s", got)
	}
	unsupported := api.EffectiveEngineVersion("unsupported")
	ds.engineVersion.Store(&unsupported)
	if got := ds.Macros(); got != nil {
		t.Errorf("unsupported engine should not select macros")
	}
}

func TestResolveEngineSelectsDuckDBMacros(t *testing.T) {
	client := &athenaclientmock.MockAthenaClient{WorkgroupEngineVersion: string(api.EffectiveEngineVersionDuckDB)}
	ds := New()
	ds.awsDS = &mockClient{api: api.NewFake(client, &models.AthenaDataSourceSettings{WorkGroup: "workgroup"})}

	if err := ds.ResolveEngine(context.Background()); err != nil {
		t.Fatal(err)
	}

	if client.RequestedWorkgroup != "workgroup" {
		t.Errorf("unexpected workgroup %q", client.RequestedWorkgroup)
	}
	if got, _ := ds.Macros()["timeGroup"](&sqlutil.Query{}, []string{"t", "'1m'"}); got != `to_timestamp(floor(epoch(t)/60)*60)` {
		t.Errorf("DuckDB should use the DuckDB dialect, got %s", got)
	}
}

func TestResolveEngineReturnsError(t *testing.T) {
	ds := New()
	ds.awsDS = &mockClient{}
	if err := ds.ResolveEngine(context.Background()); err == nil {
		t.Fatal("expected error")
	}
}
