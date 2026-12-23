package trace

import (
	"fmt"
	"os"
	//"sort"
	"strings"
	"time"

	DS "fgo/DynamicSugar"
)

const logFilePath = `c:\temp\go.log`

//var logMu sync.Mutex

// Log appends the given string, prefixed with a timestamp, to c:\temp\go.log.
func Log(s string) error {
	// logMu.Lock()
	// defer logMu.Unlock()

	f, err := os.OpenFile(logFilePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	line := fmt.Sprintf("[%s]%s\n", time.Now().Format("2006-01-02 15:04:05.000"), s)
	fmt.Print(line)

	_, err = f.WriteString(line)
	return err
}

// TraceDictionary logs the given map on a single line as "key = value" pairs
// separated by ';'. Go has no optional parameters, so message is variadic: if
// given, the first value is written before the pairs as "message: key = value; ...".
func TraceDictionary(d map[string]any, message ...string) error {
	line := formatDictionary(d)
	if len(message) > 0 && message[0] != "" {
		line = message[0] + ": " + line
	}
	return Log(line)
}

func formatDictionary(d map[string]any) string {
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s = %v", k, d[k]))
	}
	return strings.Join(parts, "; ")
}

// TraceObject logs the exported fields of o on a single line. Go has no
// optional parameters, so message is variadic: see TraceDictionary.
func TraceObject(o any, message ...string) error {
	return TraceDictionary(DS.ToDictionary(o), message...)
}