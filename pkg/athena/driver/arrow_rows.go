package driver

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/ipc"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/athena"
	"github.com/grafana/athena-datasource/pkg/athena/api"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/grafana/grafana-plugin-sdk-go/data/sqlutil"
)

// ArrowRows is a driver.Rows over the Arrow IPC stream returned for DuckDB queries.
type ArrowRows struct {
	body               io.Closer
	reader             *ipc.Reader
	schema             *arrow.Schema
	timestampLocations []*time.Location
	rec                arrow.RecordBatch
	row                int
}

func NewArrowRows(ctx context.Context, client api.Client, queryID string) (*ArrowRows, error) {
	out, err := client.GetQueryResultStream(ctx, &athena.GetQueryResultStreamInput{QueryExecutionId: aws.String(queryID)})
	if err != nil {
		return nil, err
	}
	reader, err := ipc.NewReader(out.Body)
	if err != nil {
		_ = out.Body.Close()
		return nil, err
	}
	schema := reader.Schema()
	locations := make([]*time.Location, schema.NumFields())
	for i, field := range schema.Fields() {
		timestamp, ok := field.Type.(*arrow.TimestampType)
		if !ok {
			continue
		}
		locations[i], err = timestamp.GetZone()
		if err != nil {
			reader.Release()
			_ = out.Body.Close()
			return nil, fmt.Errorf("invalid timezone for column %q: %w", field.Name, err)
		}
	}
	return &ArrowRows{body: out.Body, reader: reader, schema: schema, timestampLocations: locations}, nil
}

func (r *ArrowRows) Columns() []string {
	names := make([]string, r.schema.NumFields())
	for i, f := range r.schema.Fields() {
		names[i] = f.Name
	}
	return names
}

func (r *ArrowRows) Close() error {
	r.reader.Release()
	return r.body.Close()
}

// Next walks records then rows, skipping empty records.
func (r *ArrowRows) Next(dest []driver.Value) error {
	for r.rec == nil || r.row >= int(r.rec.NumRows()) {
		if !r.reader.Next() {
			if err := r.reader.Err(); err != nil {
				return err
			}
			return io.EOF
		}
		r.rec, r.row = r.reader.RecordBatch(), 0
	}
	for i := range dest {
		dest[i] = arrowValue(r.rec.Column(i), r.row, r.timestampLocations[i])
	}
	r.row++
	return nil
}

// ColumnTypeDatabaseTypeName reports the Arrow type.
func (r *ArrowRows) ColumnTypeDatabaseTypeName(index int) string {
	return r.schema.Field(index).Type.String()
}

// ColumnTypeScanType returns the nullable database/sql type used to scan the Arrow column.
func (r *ArrowRows) ColumnTypeScanType(index int) reflect.Type {
	switch r.schema.Field(index).Type.ID() {
	case arrow.INT8, arrow.INT16:
		return reflect.TypeOf(sql.NullInt16{})
	case arrow.INT32:
		return reflect.TypeOf(sql.NullInt32{})
	case arrow.INT64, arrow.UINT8, arrow.UINT16, arrow.UINT32:
		return reflect.TypeOf(sql.NullInt64{})
	case arrow.FLOAT32, arrow.FLOAT64:
		return reflect.TypeOf(sql.NullFloat64{})
	case arrow.BOOL:
		return reflect.TypeOf(sql.NullBool{})
	case arrow.DATE32, arrow.DATE64, arrow.TIME32, arrow.TIME64, arrow.TIMESTAMP:
		return reflect.TypeOf(sql.NullTime{})
	default:
		return reflect.TypeOf(sql.NullString{})
	}
}

func (r *ArrowRows) ColumnTypeNullable(index int) (nullable, ok bool) {
	return true, true
}

// Uint64Converter preserves Arrow uint64 values as nullable Grafana uint64 fields.
// The other uint types safely widen to int64, but a uint64 can exceed math.MaxInt64.
func Uint64Converter() sqlutil.Converter {
	return sqlutil.Converter{
		Name:          "uint64",
		InputScanType: reflect.TypeOf(sql.NullString{}),
		InputTypeName: arrow.PrimitiveTypes.Uint64.String(),
		FrameConverter: sqlutil.FrameConverter{
			FieldType: data.FieldTypeNullableUint64,
			ConverterFunc: func(in interface{}) (interface{}, error) {
				value := in.(*sql.NullString)
				if !value.Valid {
					return (*uint64)(nil), nil
				}
				parsed, err := strconv.ParseUint(value.String, 10, 64)
				if err != nil {
					return nil, err
				}
				return &parsed, nil
			},
		},
	}
}

// arrowValue converts to a driver.Value. Nested and unhandled types are rendered with
// the array's ValueStr, which is JSON for nested values.
func arrowValue(col arrow.Array, i int, timestampLocation *time.Location) driver.Value {
	// Null arrays have no validity bitmap, so IsNull reports false for them.
	if col.DataType().ID() == arrow.NULL || col.IsNull(i) {
		return nil
	}
	switch a := col.(type) {
	case *array.Int8:
		return int64(a.Value(i))
	case *array.Int16:
		return int64(a.Value(i))
	case *array.Int32:
		return int64(a.Value(i))
	case *array.Int64:
		return a.Value(i)
	case *array.Uint8:
		return int64(a.Value(i))
	case *array.Uint16:
		return int64(a.Value(i))
	case *array.Uint32:
		return int64(a.Value(i))
	case *array.Uint64:
		return strconv.FormatUint(a.Value(i), 10)
	case *array.Float32:
		return float64(a.Value(i))
	case *array.Float64:
		return a.Value(i)
	case *array.Boolean:
		return a.Value(i)
	case *array.String:
		return a.Value(i)
	case *array.LargeString:
		return a.Value(i)
	case *array.Binary:
		return string(a.Value(i))
	case *array.LargeBinary:
		return string(a.Value(i))
	case *array.Date32:
		return a.Value(i).ToTime()
	case *array.Date64:
		return a.Value(i).ToTime()
	case *array.Time32:
		return a.Value(i).ToTime(a.DataType().(*arrow.Time32Type).Unit)
	case *array.Time64:
		return a.Value(i).ToTime(a.DataType().(*arrow.Time64Type).Unit)
	case *array.Timestamp:
		t := a.DataType().(*arrow.TimestampType)
		return a.Value(i).ToTime(t.Unit).In(timestampLocation)
	case *array.Decimal128:
		return a.Value(i).ToString(a.DataType().(arrow.DecimalType).GetScale())
	case *array.Decimal256:
		return a.Value(i).ToString(a.DataType().(arrow.DecimalType).GetScale())
	default:
		return col.ValueStr(i)
	}
}
