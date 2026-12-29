APP := build/AppleAmp.app
INSTALLED := /Applications/AppleAmp.app
SOURCES := $(wildcard Sources/*.swift)
SWIFTC := swiftc -swift-version 5 -target arm64-apple-macosx15.0 -module-cache-path build/cache

.PHONY: app run install test clean

app: $(APP)

$(APP): $(SOURCES) $(wildcard Resources/*)
	mkdir -p $(APP)/Contents/MacOS $(APP)/Contents/Resources
	$(SWIFTC) -O $(SOURCES) -o $(APP)/Contents/MacOS/AppleAmp
	cp Resources/Info.plist $(APP)/Contents/
	cp Resources/Music.applescript $(APP)/Contents/Resources/
	codesign --force --sign - $(APP)
	touch $(APP)

run: app
	open $(APP)

install: app
	rm -rf $(INSTALLED)
	ditto $(APP) $(INSTALLED)

test:
	mkdir -p build
	$(SWIFTC) $(filter-out Sources/main.swift,$(SOURCES)) Tests/main.swift -o build/tests
	build/tests

clean:
	rm -rf build
