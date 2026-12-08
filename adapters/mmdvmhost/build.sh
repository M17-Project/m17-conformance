#!/bin/sh
# SPDX-License-Identifier: GPL-2.0-only
#
# Builds adapter-mmdvmhost inside the bookworm VM (run by `make
# adapter-mmdvmhost` over ssh). $1 is the repository root as seen in the VM,
# $2 the 8-character MMDVMHost commit whose sources `make` unpacked into
# bin/mmdvmhost/<commit>/src. The sources are compiled without being read.
set -eu
ROOT=$1
COMMIT=$2
GO=${GO:-$HOME/sdk/go1.27.4/bin/go}
D=$ROOT/bin/mmdvmhost/$COMMIT
mkdir -p "$D/obj" "$ROOT/bin/linux-arm64"
cd "$D/obj"
# The M17 units and CM17Control with its network, and what they need to
# link: CUtils, the real logger and its MQTT connection (libmosquitto), the
# UDP socket, timers, the sync helpers and the RSSI interpolator.
UNITS="M17CRC Golay24128 M17Utils M17Convolution M17LSF M17Control M17Network Sync UDPSocket Timer StopWatch RSSIInterpolator Utils Log MQTTConnection"
for f in $UNITS; do
	g++ -std=c++17 -O2 -I"$D/src" -c "$D/src/$f.cpp"
done
rm -f "$D/libmmdvmhost-m17.a"
ar rcs "$D/libmmdvmhost-m17.a" $(for f in $UNITS; do echo $f.o; done)
cd "$ROOT/adapters/mmdvmhost"
CGO_CXXFLAGS="-std=c++17 -O2 -I$D/src" \
CGO_LDFLAGS="$D/libmmdvmhost-m17.a -lmosquitto -lstdc++" \
	"$GO" build -ldflags "-X main.commit=$COMMIT" -o "$ROOT/bin/linux-arm64/adapter-mmdvmhost" .
echo "built adapter-mmdvmhost for MMDVMHost $COMMIT"
