#!/bin/sh
# pacman keeps KnightLoader and the programs it works with up to date.
export KL_PACKAGED=1
export KL_SYSTEM_PROGRAMS="${KL_SYSTEM_PROGRAMS-1}"
exec /usr/lib/knightloader/knightloader "$@"
