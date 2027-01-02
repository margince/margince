// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The recap hooks a unit may register beside the chat-capture hook are part of
// the published extension surface.
//
//margince:extension-surface

package extension

// RecapView is what a recap hook may read about one channel's recap. It holds
// no chat message.
type RecapView struct {
	// Provider is the chat provider's key, for example "slack".
	Provider string
	// Channel is the channel's name in the chat.
	Channel string
	// Record names the CRM record the channel is linked to, as "deal Acme renewal".
	Record string
}

// RecapFacts are the extra lines the model reads about the record.
type RecapFacts struct {
	// Add are lines appended to the facts core already gives the model. At
	// most RecapFactLines lines of RecapFactCharacters characters each are
	// taken; a longer answer is ignored whole.
	Add []string
	// Reason is one of the unit's declared ChatHooks.Reasons. An answer that
	// adds lines must name one, or core ignores it.
	Reason string
}

// RecapNote is the recap as core is about to write it. A hook returns the
// whole note it wants; a field it leaves as given stays as it was.
type RecapNote struct {
	Title         string
	Summary       string
	Decisions     []string
	OpenQuestions []string
	// Hold marks the note as held: nobody reads it, whatever their access to the
	// record or the channel, until a colleague who may release it does. A hook
	// may set it and never clear it. It needs a declared Reason like a change.
	Hold bool
	// Reason is one of the unit's declared ChatHooks.Reasons. A hook that
	// changes or holds the note must name one, or core ignores the answer.
	Reason string
}

// The bounds on what a recap hook may return. An answer over a bound is ignored
// whole, so a hook can reword a recap and cannot swell one.
const (
	RecapFactLines       = 8
	RecapFactCharacters  = 300
	RecapTitleCharacters = 200
	RecapTextCharacters  = 4000
	RecapListItems       = 20
	RecapItemCharacters  = 500
)

// RecapViewReads names the parts of a recap a hook reads, in the words the
// manifest shows an operator.
func RecapViewReads() []string {
	return []string{"provider", "channel", "record"}
}

// RecapNoteReads names what RecapOutput reads on top, because it sees the
// words the model wrote about the channel's talk.
func RecapNoteReads() []string {
	return []string{"title", "summary", "decisions", "open_questions"}
}
