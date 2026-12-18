package main

import (
	"fgo/trace"
	"fgo/SystemPath"
	"fgo/SystemIoFile"
	"fgo/SystemIoDirectory"
	"fgo/util"

)

func main() {

	trace.Log("Starting NetFileSystemConsole");

	var logFileName = `C:\TEMP\go.log`
	var logFileNameOnly = SystemPath.GetFileName(logFileName)
	var logFileParentDir = SystemPath.GetDirectoryName(logFileName)
	trace.Log(logFileNameOnly)
	trace.Log(logFileParentDir)

	var exists = SystemIoFile.Exists(logFileName)
	trace.Log(util.ToString(exists))

	var dirExists = SystemIoDirectory.Exists(`c:\TEMP`)
	trace.Log(util.ToString(dirExists))
}