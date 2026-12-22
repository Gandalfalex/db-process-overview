package sqlsafe

import (
	"reflect"
	"testing"
)

func TestClassifyOracle(t *testing.T) {
	tests := []struct {
		sql  string
		want Kind
	}{
		{"select * from transfer_prot where ref_id = :order_id", Read},
		{"WITH a AS (SELECT 1 x FROM dual) SELECT * FROM a", Read},
		{"select q'[delete from t]' from dual", Read},
		{"select 'drop table x' from dual -- update t", Read},

		{"select * from t for update", Write},
		{"select x into y from t", Write},
		{"explain plan for select 1 from dual", Write},
		{"show tables", Write},
		{"insert into t values (1)", Write},
		{"delete from t where id = 1", Write},
		{"begin null; end;", Destructive},
		{"declare x number; begin null; end;", Destructive},
		{"drop table t", Destructive},
		{"commit", TxControl},
	}
	for _, tt := range tests {
		if got := Classify(tt.sql, Oracle).Kind; got != tt.want {
			t.Errorf("Classify(%q) = %v, want %v", tt.sql, got, tt.want)
		}
	}
}

func TestSplitOracle(t *testing.T) {
	if n := len(Split("select 1 from dual; select 2 from dual", Oracle)); n != 2 {
		t.Errorf("two statements: got %d", n)
	}
	if n := len(Split("select ';' from dual;", Oracle)); n != 1 {
		t.Errorf("semicolon in string and at end: got %d", n)
	}
}

func TestBinds(t *testing.T) {
	tests := []struct {
		sql  string
		want []string
	}{
		{"select 1 from dual", nil},
		{"select * from t where a = :order_id and b < sysdate - :hours / 24", []string{"ORDER_ID", "HOURS"}},
		{"select * from t where a = :x or b = :X", []string{"X"}},
		{"select '12:30', q'[:no]' from t where a = :yes -- :nope", []string{"YES"}},
		{"select /* :no */ 1 from t where a = :1", nil},
		{"select : spaced from t", nil},
	}
	for _, tt := range tests {
		if got := Binds(tt.sql, Oracle); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Binds(%q) = %v, want %v", tt.sql, got, tt.want)
		}
	}
}

func TestBindSpans(t *testing.T) {
	sql := "select ':no' from t where a = :order_id and b = :Hours"
	got := BindSpans(sql, Oracle)
	if len(got) != 2 || sql[got[0].Start:got[0].End] != ":order_id" || got[1].Name != "HOURS" || sql[got[1].Start:got[1].End] != ":Hours" {
		t.Fatalf("%+v", got)
	}
}
