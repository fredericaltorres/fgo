package trace

import (
	"fmt"
	"os"
	"time"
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
