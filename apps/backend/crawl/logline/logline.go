// Package logline writes the crawler's log: one JSON object per line on
// stdout, {"at": ISO time, "event": name, ...fields}, the same lines the
// TypeScript crawler wrote, so log searches keep working.
package logline

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

// Func writes one event with its fields. Code that logs takes one, so a command can quiet or redirect it.
type Func func(event string, fields map[string]any)

var mu sync.Mutex

// Write is the default Func: one JSON line on stdout.
func Write(event string, fields map[string]any) {
	line := make(map[string]any, len(fields)+2)
	for k, v := range fields {
		line[k] = v
	}
	line["at"] = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	line["event"] = event
	b, err := json.Marshal(line)
	if err != nil {
		b, _ = json.Marshal(map[string]any{"at": line["at"], "event": event, "logError": err.Error()})
	}
	mu.Lock()
	defer mu.Unlock()
	os.Stdout.Write(append(b, '\n'))
}
