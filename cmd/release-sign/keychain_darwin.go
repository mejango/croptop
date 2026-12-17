//go:build darwin && cgo

package main

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <string.h>

// The caller owns the 64-byte buffer for the duration of this call only.
// No update operation is available, even when the service already exists.
static OSStatus releaseSeeds(UInt8 *buffer, CFIndex length, bool create) {
    const void *keys[] = {kSecClass, kSecAttrService, kSecAttrAccount,
                         kSecAttrSynchronizable, create ? kSecValueData : kSecReturnData};
    CFDataRef data = NULL;
    if (create) {
        data = CFDataCreate(NULL, buffer, length);
        if (!data) return errSecAllocate;
    }
    const void *values[] = {kSecClassGenericPassword, CFSTR("org.croptop.release-signing.v1"),
                            CFSTR("mejango/croptop"), kCFBooleanFalse, create ? (CFTypeRef)data : kCFBooleanTrue};
    CFDictionaryRef query = CFDictionaryCreate(NULL, keys, values, 5,
        &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    if (data) CFRelease(data);
    if (!query) return errSecAllocate;
    CFTypeRef result = NULL;
    OSStatus status = create ? SecItemAdd(query, NULL) : SecItemCopyMatching(query, &result);
    CFRelease(query);
    if (!create && status == errSecSuccess) {
        if (!result || CFGetTypeID(result) != CFDataGetTypeID() || CFDataGetLength(result) != length)
            status = errSecDecode;
        else
            memcpy(buffer, CFDataGetBytePtr(result), length);
    }
    if (result) CFRelease(result);
    return status;
}
*/
import "C"

import (
	"errors"
	"fmt"

	"github.com/mejango/croptop/internal/releasemanifest"
)

func storeSeeds(seeds []byte) error {
	if len(seeds) != releasemanifest.SeedSize {
		return errors.New("expected two 32-byte release seeds")
	}
	switch status := C.releaseSeeds((*C.UInt8)(&seeds[0]), releasemanifest.SeedSize, true); status {
	case C.errSecSuccess:
		return nil
	case C.errSecDuplicateItem:
		return errors.New("release keys already exist in Keychain, refusing to replace them")
	default:
		return fmt.Errorf("adding release keys to Keychain failed (OSStatus %d)", status)
	}
}

func loadSeeds() ([]byte, error) {
	seeds := make([]byte, releasemanifest.SeedSize)
	if status := C.releaseSeeds((*C.UInt8)(&seeds[0]), releasemanifest.SeedSize, false); status != C.errSecSuccess {
		return nil, fmt.Errorf("reading release keys from Keychain failed (OSStatus %d)", status)
	}
	return seeds, nil
}
