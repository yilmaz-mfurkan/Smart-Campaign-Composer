package main

import (
	"testing"

	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/campaign"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/llm"
)

func TestChooseModel(t *testing.T) {
	for key, want := range map[string]string{"": campaign.Mock, " \t": campaign.Mock, "key": campaign.Claude, " key\r": campaign.Claude} {
		model := chooseModel(key)
		_, claude := model.LLM.(*llm.Claude)
		if model.Provider != want || claude != (want == campaign.Claude) {
			t.Errorf("%q: got %s with %T, want %s", key, model.Provider, model.LLM, want)
		}
	}
}
