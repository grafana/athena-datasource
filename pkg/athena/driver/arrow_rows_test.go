package driver

import (
	"bytes"
	"context"
	"database/sql/driver"
	"io"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/decimal128"
	"github.com/apache/arrow-go/v18/arrow/ipc"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/grafana/athena-datasource/pkg/athena/api"
	athenaclientmock "github.com/grafana/athena-datasource/pkg/athena/api/mock"
	"github.com/grafana/athena-datasource/pkg/athena/models"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/grafana/grafana-plugin-sdk-go/data/sqlutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func arrowFixture(t *testing.T) []byte {
	return arrowFixtureWithTimezone(t, "UTC")
}

func arrowFixtureWithTimezone(t *testing.T, timezone string) []byte {
	schema := arrow.NewSchema([]arrow.Field{
		{Name: "i", Type: arrow.PrimitiveTypes.Int64, Nullable: true},
		{Name: "u", Type: arrow.PrimitiveTypes.Uint64, Nullable: true},
		{Name: "s", Type: arrow.BinaryTypes.String, Nullable: true},
		{Name: "ts", Type: &arrow.TimestampType{Unit: arrow.Microsecond, TimeZone: timezone}, Nullable: true},
		{Name: "d", Type: &arrow.Decimal128Type{Precision: 10, Scale: 4}, Nullable: true},
		{Name: "l", Type: arrow.ListOf(arrow.PrimitiveTypes.Int32), Nullable: true},
		{Name: "r", Type: arrow.StructOf(arrow.Field{Name: "a", Type: arrow.PrimitiveTypes.Int32, Nullable: true}), Nullable: true},
		{Name: "n", Type: arrow.Null, Nullable: true},
	}, nil)
	b := array.NewRecordBuilder(memory.DefaultAllocator, schema)
	defer b.Release()

	b.Field(0).(*array.Int64Builder).Append(42)
	b.Field(1).(*array.Uint64Builder).Append(math.MaxUint64)
	b.Field(2).(*array.StringBuilder).Append("x")
	b.Field(3).(*array.TimestampBuilder).Append(arrow.Timestamp(1_700_000_000_000_001)) // 2023-11-14T22:13:20.000001Z
	b.Field(4).(*array.Decimal128Builder).Append(decimal128.FromI64(1234567))
	lb := b.Field(5).(*array.ListBuilder)
	lb.Append(true)
	lb.ValueBuilder().(*array.Int32Builder).AppendValues([]int32{1, 2}, nil)
	sb := b.Field(6).(*array.StructBuilder)
	sb.Append(true)
	sb.FieldBuilder(0).(*array.Int32Builder).Append(7)
	b.Field(7).AppendNull()
	for _, f := range b.Fields() {
		f.AppendNull()
	}
	rec := b.NewRecordBatch()
	defer rec.Release()
	empty := b.NewRecordBatch()
	defer empty.Release()

	var buf bytes.Buffer
	w := ipc.NewWriter(&buf, ipc.WithSchema(schema))
	require.NoError(t, w.Write(rec))
	require.NoError(t, w.Write(empty))
	require.NoError(t, w.Close())
	return buf.Bytes()
}

func TestArrowRows(t *testing.T) {
	m := &athenaclientmock.MockAthenaClient{ResultStream: arrowFixture(t)}
	rows, err := NewArrowRows(context.Background(), m, "q")
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	assert.Equal(t, []string{"i", "u", "s", "ts", "d", "l", "r", "n"}, rows.Columns())
	assert.Equal(t, "int64", rows.ColumnTypeDatabaseTypeName(0))
	for i, want := range []string{"sql.NullInt64", "sql.NullString", "sql.NullString", "sql.NullTime", "sql.NullString", "sql.NullString", "sql.NullString", "sql.NullString"} {
		assert.Equal(t, want, rows.ColumnTypeScanType(i).String())
	}

	dest := make([]driver.Value, 8)
	require.NoError(t, rows.Next(dest))
	assert.Equal(t, []driver.Value{
		int64(42), "18446744073709551615", "x", time.Date(2023, 11, 14, 22, 13, 20, 1000, time.UTC), "123.4567", "[1,2]", `{"a":7}`, nil,
	}, dest)
	require.NoError(t, rows.Next(dest))
	assert.Equal(t, make([]driver.Value, 8), dest)
	assert.Equal(t, io.EOF, rows.Next(dest))

	_, err = NewArrowRows(context.Background(), m, athenaclientmock.FAKE_ERROR)
	assert.Error(t, err)
}

func TestNewArrowRowsRejectsInvalidTimezone(t *testing.T) {
	m := &athenaclientmock.MockAthenaClient{ResultStream: arrowFixtureWithTimezone(t, "invalid")}
	_, err := NewArrowRows(context.Background(), m, "q")
	require.ErrorContains(t, err, `invalid timezone for column "ts"`)
}

func TestArrowRows_FrameFromRows(t *testing.T) {
	m := &athenaclientmock.MockAthenaClient{CalledTimesCountDown: 1, WorkgroupEngineVersion: "DuckDB", ResultStream: arrowFixture(t)}
	engineVersion := &atomic.Pointer[api.EffectiveEngineVersion]{}
	duckDB := api.EffectiveEngineVersionDuckDB
	engineVersion.Store(&duckDB)
	d, err := New(context.Background(), api.NewFake(m, &models.AthenaDataSourceSettings{}), engineVersion)
	require.NoError(t, err)
	db, err := d.OpenDB()
	require.NoError(t, err)

	sqlRows, err := db.QueryContext(context.Background(), "q")
	require.NoError(t, err)
	assert.Equal(t, 1, m.CalledTimesCounter)
	frame, err := sqlutil.FrameFromRows(sqlRows, -1, Uint64Converter())
	require.NoError(t, err)

	assert.Equal(t, 2, frame.Rows())
	for i, want := range []data.FieldType{
		data.FieldTypeNullableInt64, data.FieldTypeNullableUint64, data.FieldTypeNullableString,
		data.FieldTypeNullableTime, data.FieldTypeNullableString, data.FieldTypeNullableString, data.FieldTypeNullableString,
		data.FieldTypeNullableString,
	} {
		assert.Equal(t, want, frame.Fields[i].Type(), frame.Fields[i].Name)
	}
	assert.Equal(t, uint64(math.MaxUint64), *frame.Fields[1].At(0).(*uint64))
	assert.Nil(t, frame.Fields[1].At(1))
	assert.Nil(t, frame.Fields[7].At(0))
}
