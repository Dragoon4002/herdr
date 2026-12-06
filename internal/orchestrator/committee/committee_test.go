package committee

import (
	"testing"

	"github.com/snehendu098/herdr/internal/llm/llmtest"
)

func input(kind string) Input {
	return Input{Asset: "HBAR", Kind: kind, Snapshot: `{"price":{"px":"0.09"}}`, Forecast: `{"p_up":0.74}`}
}

func TestCryptoCommitteeRunsFullPipeline(t *testing.T) {
	quick, deep := llmtest.New(""), llmtest.New("Overweight")
	res, err := Run(t.Context(), Models{Quick: quick, Deep: deep}, 2, input(KindCrypto))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"technical", "news", "onchain", "derivatives"} {
		if res.Reports[name] == "" {
			t.Fatalf("missing report %s: %+v", name, res.Reports)
		}
	}
	if deep.Count("Bull researcher") != 2 || deep.Count("Bear researcher") != 2 || len(res.Debate) != 4 {
		t.Fatalf("debate rounds bull=%d bear=%d turns=%d", deep.Count("Bull researcher"), deep.Count("Bear researcher"), len(res.Debate))
	}
	if res.Debate[0].Side != "bull" || res.Debate[1].Side != "bear" || res.Debate[3].Round != 2 {
		t.Fatalf("debate %+v", res.Debate)
	}
	if want := int64(15 * (len(quick.Calls()) + len(deep.Calls()))); res.Tokens != want {
		t.Fatalf("tokens %d want %d", res.Tokens, want)
	}
	if len(res.Risk) != 3 || res.Trader == "" {
		t.Fatalf("risk %+v trader %q", res.Risk, res.Trader)
	}
	if len(res.Legends) != 1 || res.Legends[0].Legend != "druckenmiller" || res.Legends[0].Signal != "bullish" {
		t.Fatalf("legends %+v", res.Legends)
	}
	if res.Verdict.Verdict != "Overweight" || res.Verdict.Confidence != 72 || res.Verdict.Stop != "0.08" {
		t.Fatalf("verdict %+v", res.Verdict)
	}
}

func TestStockCommitteeConsultsAllLegends(t *testing.T) {
	res, err := Run(t.Context(), Models{Quick: llmtest.New(""), Deep: llmtest.New("Hold")}, 1, input(KindStock))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Legends) != 5 {
		t.Fatalf("legends %+v", res.Legends)
	}
}

func TestDebateRoundsDefault(t *testing.T) {
	deep := llmtest.New("Hold")
	if _, err := Run(t.Context(), Models{Quick: llmtest.New(""), Deep: deep}, 0, input(KindCrypto)); err != nil {
		t.Fatal(err)
	}
	if deep.Count("Bull researcher") != DEFAULT_DEBATE_ROUNDS {
		t.Fatalf("bull calls %d", deep.Count("Bull researcher"))
	}
}

func TestDebateRoundsClampToOneThroughThree(t *testing.T) {
	for asked, want := range map[int]int{50: MAX_DEBATE_ROUNDS, 1: 1} {
		deep := llmtest.New("Hold")
		if _, err := Run(t.Context(), Models{Quick: llmtest.New(""), Deep: deep}, asked, input(KindCrypto)); err != nil {
			t.Fatal(err)
		}
		if got := deep.Count("Bull researcher"); got != want {
			t.Fatalf("rounds %d ran %d bull turns, want %d", asked, got, want)
		}
	}
}
