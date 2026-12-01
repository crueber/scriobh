// The trampoline confstr is called through (see userdir_darwin.go), as golang.org/x/sys/unix writes its own.

#include "textflag.h"

TEXT libc_confstr_trampoline<>(SB),NOSPLIT,$0-0
	JMP	libc_confstr(SB)
GLOBL	·libc_confstr_trampoline_addr(SB), RODATA, $8
DATA	·libc_confstr_trampoline_addr(SB)/8, $libc_confstr_trampoline<>(SB)
