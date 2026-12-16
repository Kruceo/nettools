//go:build darwin && cgo && dev

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework UniformTypeIdentifiers
#import <Cocoa/Cocoa.h>

static void setDevelopmentDockIcon(const void *bytes, size_t size) {
    // Copy the embedded PNG before returning to Go; the main queue runs later.
    NSData *data = [[NSData alloc] initWithBytes:bytes length:size];
    dispatch_async(dispatch_get_main_queue(), ^{
        NSImage *image = [[NSImage alloc] initWithData:data];
        if (image != nil) {
            [[NSApplication sharedApplication] setApplicationIconImage:image];
        }
        [image release];
        [data release];
    });
}
*/
import "C"

import (
	_ "embed"
	"unsafe"
)

//go:embed build/appicon.png
var developmentDockIcon []byte

func setDevelopmentDockIcon() {
	C.setDevelopmentDockIcon(unsafe.Pointer(unsafe.SliceData(developmentDockIcon)), C.size_t(len(developmentDockIcon)))
}
