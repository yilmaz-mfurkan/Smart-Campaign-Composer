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

// stale says whether a text with this basis no longer fits. It compares the
// values and not a version number, so restoring a rule makes the text current
// again. A text without a basis is stale, because its zero rule equals nothing.
func (b Basis) stale(current Basis) bool {
	return !b.Rule.Equal(current.Rule) || b.Intent != current.Intent
}
