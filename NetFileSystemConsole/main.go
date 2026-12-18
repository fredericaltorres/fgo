package main

import (
	"fgo/trace"
	"fgo/SystemPath"
)

func main() {

	trace.Log("Starting NetFileSystemConsole");

	var logFileName = `C:\TEMP\go.log`
	var logFileNameOnly = SystemPath.GetFileName(logFileName)
	var logFileParentDir = SystemPath.GetDirectoryName(logFileName)
	trace.Log(logFileNameOnly)
	trace.Log(logFileParentDir)
}