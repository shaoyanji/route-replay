package router

import "testing"

func TestTokenKey(t *testing.T) {
	a := Token{Address: "0x1", Chain: "ethereum"}
	b := Token{Address: "0x1", Chain: "polygon"}
	if a.Key() == b.Key() {
		t.Error("same address on different chains must not collide")
	}
	if a.Key() != "ethereum:0x1" {
		t.Errorf("key = %q", a.Key())
	}
}

func TestTokenKeyWithoutChain(t *testing.T) {
	if got := (Token{Address: "0x1"}).Key(); got != "0x1" {
		t.Errorf("key = %q", got)
	}
}

func TestAmountBig(t *testing.T) {
	a := Amount{Units: "123456789012345678901234567890"}
	n, err := a.Big()
	if err != nil {
		t.Fatal(err)
	}
	if n.String() != "123456789012345678901234567890" {
		t.Errorf("got %s", n)
	}
}

func TestAmountBigRejectsGarbage(t *testing.T) {
	if _, err := (Amount{Units: "12.5"}).Big(); err == nil {
		t.Error("expected an error for a non-integer amount")
	}
}

func TestAmountFloatAppliesDecimals(t *testing.T) {
	a := Amount{Token: Token{Decimals: 6}, Units: "1500000"}
	f, err := a.Float()
	if err != nil {
		t.Fatal(err)
	}
	if f != 1.5 {
		t.Errorf("float = %v, want 1.5", f)
	}
}

func TestAmountFloatZeroDecimals(t *testing.T) {
	f, err := Amount{Token: Token{Decimals: 0}, Units: "42"}.Float()
	if err != nil {
		t.Fatal(err)
	}
	if f != 42 {
		t.Errorf("float = %v, want 42", f)
	}
}

func TestIntentValidate(t *testing.T) {
	usdc := Token{Symbol: "USDC", Address: "0xA0b8", Chain: "ethereum", Decimals: 6}
	weth := Token{Symbol: "WETH", Address: "0xC02a", Chain: "ethereum", Decimals: 18}
	good := Intent{
		ID:       "i-1",
		TokenIn:  usdc,
		TokenOut: weth,
		AmountIn: Amount{Token: usdc, Units: "1000000"},
		MinOut:   Amount{Token: weth, Units: "400000000000000"},
	}
	if err := good.Validate(); err != nil {
		t.Fatalf("valid intent rejected: %v", err)
	}

	cases := map[string]Intent{
		"no id":       {TokenIn: usdc, TokenOut: weth, AmountIn: Amount{Token: usdc, Units: "1"}},
		"self swap":   {ID: "x", TokenIn: usdc, TokenOut: usdc, AmountIn: Amount{Token: usdc, Units: "1"}},
		"bad amount":  {ID: "x", TokenIn: usdc, TokenOut: weth, AmountIn: Amount{Token: usdc, Units: "abc"}},
		"token drift": {ID: "x", TokenIn: usdc, TokenOut: weth, AmountIn: Amount{Token: weth, Units: "1"}},
	}
	for name, in := range cases {
		if err := in.Validate(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestFuncAdapter(t *testing.T) {
	f := Func{StrategyName: "test", Fn: func(i Intent) (Quote, error) {
		return Quote{IntentID: i.ID, Filled: true}, nil
	}}
	if f.Name() != "test" {
		t.Errorf("name = %q", f.Name())
	}
	q, err := f.Quote(Intent{ID: "abc"})
	if err != nil {
		t.Fatal(err)
	}
	if q.IntentID != "abc" {
		t.Errorf("intent id = %q", q.IntentID)
	}
}
