package main

import (
	"testing"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/campaign"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
)

func TestChooseModel(t *testing.T) {
	const haiku, opus = "claude-haiku-5-5", "claude-opus-5-6"
	for _, test := range []struct{ key, setting, provider, name string }{
		{"", "", campaign.Mock, llm.MockModel},
		{" \t", "", campaign.Mock, llm.MockModel},
		{"key", "", campaign.Claude, haiku},
		{" key\r", " \r", campaign.Claude, haiku}, // an empty line in .env
		{"key", opus, campaign.Claude, opus},
		{"key", " " + opus + "\r", campaign.Claude, opus},
		{"", opus, campaign.Mock, llm.MockModel}, // only a key switches Claude on
	} {
		model := chooseModel(test.key, test.setting)
		_, claude := model.LLM.(*llm.Claude)
		if model.Provider != test.provider || model.Name != test.name || claude != (test.provider == campaign.Claude) {
			t.Errorf("%q, %q: got %s %s with %T, want %s %s", test.key, test.setting, model.Provider, model.Name, model.LLM, test.provider, test.name)
		}
	}
}
