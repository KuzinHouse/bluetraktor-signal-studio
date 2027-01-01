#include "textflag.h"

// Two correlated harmonics and sensor noise scaled to engineering units.
TEXT ·synthesize(SB),NOSPLIT,$0-40
 MOVSD common+8(FP), X0
 MULSD ·gain(SB), X0
 ADDSD local+16(FP), X0
 MULSD ·swing(SB), X0
 ADDSD noise+24(FP), X0
 ADDSD ·one(SB), X0
 MULSD nominal+0(FP), X0
 MOVSD X0, ret+32(FP)
 RET
DATA ·gain+0(SB)/8,$2.0
GLOBL ·gain(SB),RODATA,$8
DATA ·swing+0(SB)/8,$0.013
GLOBL ·swing(SB),RODATA,$8
DATA ·one+0(SB)/8,$1.0
GLOBL ·one(SB),RODATA,$8
