package model

// GrillQuestionSpec is a design grill question as the agent writes it.
type GrillQuestionSpec struct {
	ID    string   `json:"id" jsonschema:"unique within the grill: 1-64 letters, digits, dot, underscore or dash, e.g. q7"`
	Round int      `json:"round" jsonschema:"the round that asked it: 1 for the first, then one more per round"`
	Deps  []string `json:"deps,omitempty" jsonschema:"ids of the questions whose answers this one depends on"`
	Title string   `json:"title" jsonschema:"the question, short"`
	Body  string   `json:"body,omitempty" jsonschema:"2-3 sentences of context: what hangs on the answer; inline markdown only"`
	// Level is "skim", "check", "careful" or "yours".
	Level       string `json:"level" jsonschema:"skim (low stakes), check (high stakes, clear answer), careful (high stakes, close call) or yours (taste you cannot judge)"`
	LevelReason string `json:"level_reason" jsonschema:"what drove the level, e.g. high stakes, close call"`
	Multi       bool   `json:"multi,omitempty" jsonschema:"true when the user may pick any number of the options"`
	// Options is empty for a question with no sensible options; Rec.Text then holds the recommendation.
	Options []GrillOption       `json:"options,omitempty" jsonschema:"2-4 lettered options, four whenever there are four real alternatives; empty when there are no sensible options"`
	Rec     GrillRecommendation `json:"rec"`
	// Durable marks a decision that is hard to reverse, surprising without context and a real trade-off.
	Durable bool `json:"durable,omitempty" jsonschema:"true for a locked decision: hard to reverse, surprising without context, a real trade-off"`
}

// GrillOption is one lettered answer to a grill question.
type GrillOption struct {
	Key    string `json:"key" jsonschema:"one capital letter, A for the first option"`
	Text   string `json:"text" jsonschema:"the option, short"`
	Detail string `json:"detail,omitempty" jsonschema:"one sentence on what picking it means"`
	// Ratings maps an axis key to "good", "mixed", "poor" or "na"; empty on a "yours" question.
	Ratings map[string]string `json:"ratings,omitempty" jsonschema:"axis key to good, mixed, poor or na; leave out on a yours question"`
}

// GrillRecommendation is the agent's pick for a question and why.
type GrillRecommendation struct {
	Option  string   `json:"option,omitempty" jsonschema:"the recommended option's key, on a single-choice question"`
	Options []string `json:"options,omitempty" jsonschema:"the recommended set of keys, on a multi question"`
	Text    string   `json:"text,omitempty" jsonschema:"the recommended answer, on a question without options"`
	Why     string   `json:"why" jsonschema:"one paragraph naming the trade-off and the pick's weakest axis"`
}

// GrillAnswer is the user's answer to a grill question.
type GrillAnswer struct {
	// Kind is "accept" (the recommendation), "option" (other options) or "text" (the user's own words).
	Kind    string   `json:"kind"`
	Option  string   `json:"option,omitempty"`
	Options []string `json:"options,omitempty"`
	Text    string   `json:"text,omitempty"`
}

// GrillExploreRow is one option's pros and cons.
type GrillExploreRow struct {
	Option string   `json:"option" jsonschema:"the option's key"`
	Pros   []string `json:"pros" jsonschema:"2-4 pros specific to this topic"`
	Cons   []string `json:"cons" jsonschema:"2-4 cons specific to this topic"`
}

// GrillTerm is a word the grill settled on.
type GrillTerm struct {
	Term  string   `json:"term"`
	Def   string   `json:"def" jsonschema:"one sentence"`
	Avoid []string `json:"avoid,omitempty" jsonschema:"words not to use for it"`
}

// GrillAxis is one axis options are rated on.
type GrillAxis struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// GrillMessage is one entry of a question's or the visual's discussion.
type GrillMessage struct {
	Seq int64 `json:"seq"`
	// Author is "user" or "agent".
	Author    string `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
}

// GrillQuestion is a question with where the user stands on it.
type GrillQuestion struct {
	GrillQuestionSpec `tstype:",extends"`
	// Status is "open", "answered", "deferred" or "reopened".
	Status string       `json:"status"`
	Answer *GrillAnswer `json:"answer" tstype:"GrillAnswer | null,required"`
	// Updated marks a recommendation the agent changed since the user last answered.
	Updated bool `json:"updated"`
	// Explore is the option comparison, once the agent wrote it; Exploring while the user waits for it.
	Explore   []GrillExploreRow `json:"explore"`
	Exploring bool              `json:"exploring"`
	Messages  []GrillMessage    `json:"messages"`
}

// GrillAction is one change the user makes on a grill: staged until sent, or sent on its own.
type GrillAction struct {
	// ID tells staged actions apart; empty on sent ones.
	ID string `json:"id,omitempty"`
	// Type is "answer", "note", "defer", "explore", "visualize", "visual_feedback", "continue" or "finish".
	Type       string       `json:"type"`
	QuestionID string       `json:"question_id,omitempty"`
	Answer     *GrillAnswer `json:"answer,omitempty"`
	Text       string       `json:"text,omitempty"`
}

// GrillVisual is the prototype or diagram the agent drew for a grill.
type GrillVisual struct {
	// Kind is "prototype" or "diagram".
	Kind    string `json:"kind"`
	Version int    `json:"version"`
	Note    string `json:"note"`
	HTML    string `json:"html"`
	// OutOfDate is set when answers changed since this version was drawn.
	OutOfDate bool `json:"out_of_date"`
	// Drawing is set from a draw request until the agent sets a new version or reports a failed draw.
	Drawing  bool           `json:"drawing"`
	Messages []GrillMessage `json:"messages"`
}

// GrillSession is a design grill: the agent's questions, the user's answers and what waits to be sent.
type GrillSession struct {
	ID     string `json:"id"`
	Topic  string `json:"topic"`
	Intent string `json:"intent"`
	// Doc is the design doc's path relative to Project.
	Doc     string `json:"doc"`
	Project string `json:"project"`
	// Status is "open" or "finished".
	Status string `json:"status"`
	// Note is the agent's one-line status for the user, e.g. that every branch is settled.
	Note string `json:"note"`
	// Settled is set by the agent when every branch is settled and the design doc is next; a new round clears it.
	Settled     bool            `json:"settled"`
	UseSubagent bool            `json:"use_subagent"`
	Axes        []GrillAxis     `json:"axes"`
	Terms       []GrillTerm     `json:"terms"`
	Questions   []GrillQuestion `json:"questions"`
	Visual      GrillVisual     `json:"visual"`
	Staged      []GrillAction   `json:"staged"`
	// ListenUntil is when the agent's current wait for events lapses; an agent listens until then.
	ListenUntil string `json:"listen_until"`
	// Working is set while the agent has sends it has not handled; WorkingSince is the oldest one's time.
	Working      bool   `json:"working"`
	WorkingSince string `json:"working_since"`
	// Pending is what the agent has not handled yet, oldest first.
	Pending []GrillAction `json:"pending"`
	// HandledSeq is the last send the agent acknowledged; an agent resuming waits after it.
	HandledSeq int64  `json:"handled_seq"`
	LastSeq    int64  `json:"last_seq"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// GrillSummary is a design grill as the list of grills shows it.
type GrillSummary struct {
	ID        string `json:"id"`
	Topic     string `json:"topic"`
	Intent    string `json:"intent"`
	Status    string `json:"status"`
	Questions int    `json:"questions"`
	Answered  int    `json:"answered"`
	UpdatedAt string `json:"updated_at"`
}

// GrillUpdate is the "grill:updated" event's payload; SessionID is "" when the list of grills changed.
type GrillUpdate struct {
	SessionID string `json:"session_id"`
}
