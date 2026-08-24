#!/bin/sh
set -eu
docker build -f benzhi.Dockerfile -t heatpulse:local .
