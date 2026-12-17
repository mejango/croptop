#include <Security/SecRandom.h>
#define MLD_CONFIG_CUSTOM_RANDOMBYTES
static inline int mld_randombytes(uint8_t *ptr, size_t len) {
    return SecRandomCopyBytes(kSecRandomDefault, len, ptr);
}
#include "include/Signing.h"
#include "mldsa/mldsa_native.c"
