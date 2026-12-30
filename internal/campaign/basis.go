package campaign

import (
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/content"
	"github.com/yilmaz-mfurkan/Smart-Campaign-Composer/internal/segment"
)

// Basis is what a text is written for: the audience and what to tell it. Both are
// in normal form.
//
// A generation must keep the basis from its start and store it together with the
// text. The current one at the end can be different, and storing it earlier would
// give the text from before a failed generation the wrong basis.
type Basis struct {
	Rule   segment.Rule
	Intent content.Intent
}

// changes returns what is different now. It compares the values and not a version
// number, so restoring a rule makes the text current again.
func (b Basis) changes(current Basis) (list []string) {
	for _, value := range []struct {
		name string
		same bool
	}{
		{"audience", b.Rule.Equal(current.Rule)},
		{"offer", b.Intent.OfferPercent == current.Intent.OfferPercent},
		{"tone", b.Intent.Tone == current.Intent.Tone},
		{"language", b.Intent.Language == current.Intent.Language},
		{"message_goal", b.Intent.MessageGoal == current.Intent.MessageGoal},
	} {
		if !value.same {
			list = append(list, value.name)
		}
	}
	return list
}

// stale says whether a text with this basis no longer fits. A text without a basis
// is stale, because its zero rule equals nothing.
func (b Basis) stale(current Basis) bool { return len(b.changes(current)) > 0 }
