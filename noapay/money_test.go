package noapay

import (
	"encoding/json"
	"testing"
)

func TestParseTomanShapes(t *testing.T) {
	tests := map[string]string{
		"150000":    "150000",
		"150000.00": "150000",
		"0":         "0",
		"0.5":       "0.5",
		"100007.00": "100007",
		"-250":      "-250",
		"1.234567":  "1.234567",
		"1.2345678": "1.234568", // rounds the seventh digit
	}
	for in, want := range tests {
		got, err := ParseToman(in)
		if err != nil {
			t.Fatalf("ParseToman(%q): %v", in, err)
		}
		if got.String() != want {
			t.Errorf("ParseToman(%q) = %q, want %q", in, got.String(), want)
		}
	}
	for _, bad := range []string{"", "abc", "1,000", "12 Toman", "--1", "1.2.3"} {
		if _, err := ParseToman(bad); err == nil {
			t.Errorf("ParseToman(%q) accepted an invalid amount", bad)
		}
	}
}

func TestTomanJSONEquality(t *testing.T) {
	type invoice struct {
		Total Toman `json:"total_toman"`
	}
	var created, fetched, webhook invoice
	if err := json.Unmarshal([]byte(`{"total_toman":150000}`), &created); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"total_toman":"150000.00"}`), &fetched); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"total_toman":"150007.00"}`), &webhook); err != nil {
		t.Fatal(err)
	}
	if !created.Total.Equal(fetched.Total) {
		t.Fatalf("number and string forms differ: %s vs %s", created.Total, fetched.Total)
	}
	if created.Total.Equal(webhook.Total) {
		t.Fatal("different amounts compared equal")
	}
	if created.Total != fetched.Total { // comparable struct
		t.Fatal("Toman values should be comparable with ==")
	}
}

func TestTomanNullAndDisplay(t *testing.T) {
	var amount Toman
	if err := json.Unmarshal([]byte(`null`), &amount); err != nil {
		t.Fatal(err)
	}
	if !amount.IsZero() {
		t.Fatal("null should decode to zero")
	}
	cases := map[string]string{
		"150000.00": "150000",
		"150007.50": "150007.5",
		"0":         "0",
	}
	for in, want := range cases {
		got, err := ParseToman(in)
		if err != nil {
			t.Fatal(err)
		}
		if got.String() != want {
			t.Errorf("String(%q) = %q, want %q", in, got.String(), want)
		}
	}
	v, _ := ParseToman("150000.00")
	if v.StringFixed(2) != "150000.00" {
		t.Errorf("StringFixed(2) = %q", v.StringFixed(2))
	}
	if v.Rial() != 1_500_000 {
		t.Errorf("Rial() = %d", v.Rial())
	}
	if v.Whole() != 150000 {
		t.Errorf("Whole() = %d", v.Whole())
	}
}

func TestTomanArithmetic(t *testing.T) {
	a, _ := ParseToman("100000.50")
	b, _ := ParseToman("0.50")
	if got := a.Add(b).String(); got != "100001" {
		t.Errorf("Add = %s", got)
	}
	if got := a.Sub(b).String(); got != "100000" {
		t.Errorf("Sub = %s", got)
	}
	if a.Cmp(b) <= 0 {
		t.Error("Cmp should report a > b")
	}
}
