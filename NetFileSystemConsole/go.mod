module NetFileSystemConsole

go 1.27.5

require (
	fgo/console v0.0.0
	fgo/SystemPath v0.0.0
	fgo/list v0.0.0
	fgo/trace v0.0.0
	fgo/util v0.0.0
	fgo/SystemIoFile v0.0.0
	fgo/SystemIoDirectory v0.0.0
)

replace fgo/trace => ../trace
replace fgo/list => ../list
replace fgo/console => ../console
replace fgo/SystemPath => ../SystemPath
replace fgo/SystemIoFile => ../SystemIoFile
replace fgo/SystemIoDirectory => ../SystemIoDirectory
replace fgo/util => ../util
