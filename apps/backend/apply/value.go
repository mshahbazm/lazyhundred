package apply

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strings"
)

// Value is an answer's value: one text, or a list of option labels (a
// multiselect). In JSON it is a string or an array of strings.
type Value struct {
	Text   string
	List   []string
	IsList bool
}

// TextValue makes a one-text value.
func TextValue(s string) Value { return Value{Text: s} }

// ListValue makes a list value.
func ListValue(items []string) Value {
	if items == nil {
		items = []string{}
	}
	return Value{List: items, IsList: true}
}

// String is the value as one text: a list joined with ", ".
func (v Value) String() string {
	if v.IsList {
		return strings.Join(v.List, ", ")
	}
	return v.Text
}

// Items is the value as a list: a text is a list of one.
func (v Value) Items() []string {
	if v.IsList {
		return v.List
	}
	return []string{v.Text}
}

// IsBlank says whether nothing was answered: an empty list, or only spaces.
func (v Value) IsBlank() bool {
	if v.IsList {
		return len(v.List) == 0
	}
	return strings.TrimSpace(v.Text) == ""
}

// Same says whether two values say the same, the way a person reads them.
func (v Value) Same(other Value) bool {
	return strings.TrimSpace(v.String()) == strings.TrimSpace(other.String())
}

// TooLong reports whether an answer is over what a form field holds: text
// of 20,000 characters, or a list of 100 items of 500 characters.
func (v Value) TooLong() bool {
	if !v.IsList {
		return len([]rune(v.Text)) > 20_000
	}
	if len(v.List) > 100 {
		return true
	}
	for _, item := range v.List {
		if len([]rune(item)) > 500 {
			return true
		}
	}
	return false
}

func (v Value) MarshalJSON() ([]byte, error) {
	if v.IsList {
		return json.Marshal(v.Items())
	}
	return json.Marshal(v.Text)
}

func (v *Value) UnmarshalJSON(data []byte) error {
	switch jsontext.Value(data).Kind() {
	case '"':
		*v = Value{}
		return json.Unmarshal(data, &v.Text)
	case '[':
		var items []string
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		*v = ListValue(items)
		return nil
	}
	return errors.New("an answer is a text or a list of texts")
}

// Options are a question's choices: null in JSON for a question without any
// (text, file…), a list for select, multiselect and boolean.
type Options []Option

func (o Options) MarshalJSON() ([]byte, error) {
	if o == nil {
		return []byte("null"), nil
	}
	return json.Marshal([]Option(o))
}
