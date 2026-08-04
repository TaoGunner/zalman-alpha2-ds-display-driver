FROM golang:1.26 AS build
WORKDIR /src
# gousb links against libusb (cgo), unlike the reference project.
RUN apt-get update && apt-get install -y --no-install-recommends libusb-1.0-0-dev pkg-config gcc \
    && rm -rf /var/lib/apt/lists/*
COPY . .
RUN CGO_ENABLED=1 go build -o zalman-alpha2-ds .

FROM debian:bookworm-slim AS release
RUN apt-get update && apt-get install -y --no-install-recommends libusb-1.0-0 \
    && rm -rf /var/lib/apt/lists/*
# NVML (go-nvml) is dlopen'd at runtime, not linked: libnvidia-ml.so.1 comes
# with the NVIDIA host driver, not in this image. To get full GPU stats when
# running the container on a host with an NVIDIA driver, mount it read-only:
#   -v /usr/lib/x86_64-linux-gnu/libnvidia-ml.so.1:/usr/lib/x86_64-linux-gnu/libnvidia-ml.so.1:ro
COPY --from=build /src/zalman-alpha2-ds /usr/local/bin/zalman-alpha2-ds
COPY 99-zalman-alpha2-ds.rules /etc/udev/rules.d/99-zalman-alpha2-ds.rules
COPY zalman-alpha2-ds.service /etc/systemd/system/zalman-alpha2-ds.service
