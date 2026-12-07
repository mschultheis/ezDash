#!/bin/sh
# DEV ONLY - demo script source: output format version 1 with a status derived
# from the load, two values, one text and 10 minutes of backfilled "queue" history.
# POSIX sh + awk + date only, so it also runs on macOS and Alpine/busybox.
now=$(date +%s)
awk -v now="$now" 'BEGIN {
	pi = 3.14159265
	load = 1.2 + 1.0 * sin(2 * pi * now / 300)
	queue = 40 + 25 * sin(2 * pi * now / 240)
	status = "ok"
	if (load > 2) status = "warn"
	printf "{\"version\":1,\"status\":\"%s\",\"message\":\"load %.1f\",", status, load
	printf "\"values\":{\"load\":%.2f,\"queue\":%.0f},", load, queue
	printf "\"texts\":{\"host\":\"demo-host\"},\"series\":{\"queue\":["
	for (i = 10; i >= 0; i--) {
		t = now - i * 60
		printf "%s[%d,%.0f]", (i < 10 ? "," : ""), t, 40 + 25 * sin(2 * pi * t / 240)
	}
	printf "]}}\n"
}'
