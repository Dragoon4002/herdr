package money

import "testing"

func TestParseAndString(t *testing.T) {
	cases := []struct {
		in       string
		decimals uint8
		units    string
		out      string
	}{
		{"12.345", 6, "12345000", "12.345"},
		{"0.00000001", 8, "1", "0.00000001"},
		{"100", 8, "10000000000", "100"},
		{"-1.5", 6, "-1500000", "-1.5"},
		{"0", 6, "0", "0"},
		{"123456789012345678901234567890", 18, "123456789012345678901234567890000000000000000000", "123456789012345678901234567890"},
	}
	for _, c := range cases {
		a, err := Parse(c.in, c.decimals)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.in, err)
		}
		if got := a.Units().String(); got != c.units {
			t.Errorf("Parse(%q).Units() = %s, want %s", c.in, got, c.units)
		}
		if got := a.String(); got != c.out {
			t.Errorf("Parse(%q).String() = %s, want %s", c.in, got, c.out)
		}
	}
}

func TestParseRejects(t *testing.T) {
	for _, in := range []string{"", "1.2345678", "abc", "1.2.3", "1e5", ".", "-"} {
		if _, err := Parse(in, 6); err == nil {
			t.Errorf("Parse(%q) should fail", in)
		}
	}
}

func TestArithmetic(t *testing.T) {
	a := MustParse("1.5", 6)
	b := MustParse("0.25", 6)

	sum, err := a.Add(b)
	if err != nil || sum.String() != "1.75" {
		t.Fatalf("Add = %v, %v", sum, err)
	}
	diff, err := b.Sub(a)
	if err != nil || diff.String() != "-1.25" || !diff.IsNegative() {
		t.Fatalf("Sub = %v, %v", diff, err)
	}
	if a.Cmp(b) != 1 || b.Cmp(a) != -1 || a.Cmp(a) != 0 {
		t.Fatal("Cmp wrong")
	}
}

func TestMismatchedDecimals(t *testing.T) {
	if _, err := MustParse("1", 6).Add(MustParse("1", 8)); err == nil {
		t.Fatal("Add across decimals should fail")
	}
}

func TestMulBps(t *testing.T) {
	got := MustParse("200", 6).MulBps(150)
	if got.String() != "3" {
		t.Fatalf("200 * 1.5%% = %s, want 3", got)
	}
	floor := MustParse("0.000001", 6).MulBps(5000)
	if floor.String() != "0" {
		t.Fatalf("rounds toward zero, got %s", floor)
	}
}

func TestUnitsIsCopy(t *testing.T) {
	a := MustParse("1", 6)
	a.Units().SetInt64(99)
	if a.String() != "1" {
		t.Fatal("Units must not expose internal state")
	}
}
