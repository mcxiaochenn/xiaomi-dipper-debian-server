# Kernel Patches & Build Guide (`6.12.117-dipper`)

> **License**: All patches in `patches/kernel/` and prebuilt kernel binaries/modules in GitHub Releases are licensed under **GPL-2.0-only** (`../LICENSE-GPL-2.0`).

## Upstream Base
- **Kernel**: Mobian `linux-6.12-sdm845` (`6.12.117-1`)
- **Device Port Patches**: [`taygoth/dipper-mainline-port`](https://github.com/taygoth/dipper-mainline-port) (`tcpm-pmi8998` 0001–0004 + `dipper-port` 0001–0009)

## Additional Server Patches Included Here

1. **`0001-power-supply-qcom_pmi8998_charger-add-charge-behaviour.patch`**
   - Adds `POWER_SUPPLY_PROP_CHARGE_BEHAVIOUR` (`auto` / `inhibit-charge`) to `qcom_pmi8998_charger.c` by toggling `CHARGING_ENABLE_CMD` bit 0.
   - Enables hardware-level 60%–80% battery protection without unplugging power.
2. **`0002-wifi-ath10k-disable-vht-and-avoid-amsdu-recovery-crash.patch`**
   - Disables 802.11ac VHT (`vht_cap.vht_supported = false`) and clears oversized A-MSDU/MPDU capability bits in `ath10k/mac.c`, and purges incomplete A-MSDU fragments on `-EAGAIN` in `ath10k/htt_rx.c` instead of triggering firmware recovery.
   - Fixes the notorious WCN3990 (`WLAN.HL.2.0.c3-00534`) `failed to extract amsdu: -11` -> `firmware crashed!` bug on Xiaomi Mi 8. Verified over 5.0 GB continuous traffic at up to **157 Mbps** with **0 crashes**.
3. **`mi8-server.config.fragment`**
   - Key kernel config options: `CONFIG_LOCALVERSION="-dipper"`, `CONFIG_IKCONFIG_PROC=y`, `CONFIG_USB_ETH_EEM=n` (CDC ECM), `CONFIG_DRM_PANEL_SAMSUNG_EA8074=y`, `CONFIG_ATH10K_SNOC=m`, USB Ethernet (`r8152`, `ax88179`), and full Docker/container support (`OVERLAY_FS`, `BRIDGE`, `VETH`, `NETFILTER`, `NF_TABLES`, `MEMCG`, `CGROUP_PIDS`, `USER_NS`).

## Reproducing the Build (Debian/Ubuntu x86_64 or WSL2)

```bash
# 1. Install cross-compile dependencies
sudo apt-get install -y gcc-aarch64-linux-gnu bc bison flex libssl-dev libelf-dev cpio zstd mkbootimg

# 2. Unpack Mobian linux-6.12-sdm845_6.12.117 source & apply dipper-mainline-port patches
#    (Place working tree in /var/tmp/mi8_kernel/src — avoid small tmpfs /tmp in WSL2)

# 3. Apply this repo's two patches
cd /var/tmp/mi8_kernel/src
patch -p1 < /path/to/xiaomi-dipper-debian-server/patches/kernel/0001-power-supply-qcom_pmi8998_charger-add-charge-behaviour.patch
patch -p1 < /path/to/xiaomi-dipper-debian-server/patches/kernel/0002-wifi-ath10k-disable-vht-and-avoid-amsdu-recovery-crash.patch

# 4. Merge config fragment & build Image.gz + DTB + modules
scripts/kconfig/merge_config.sh -m .config /path/to/mi8-server.config.fragment
make ARCH=arm64 CROSS_COMPILE=aarch64-linux-gnu- olddefconfig
make -j$(nproc) ARCH=arm64 CROSS_COMPILE=aarch64-linux-gnu- Image.gz qcom/sdm845-xiaomi-dipper.dtb modules

# 5. Append DTB to Image.gz and pack Android boot.img with updated zstd initramfs
cat arch/arm64/boot/Image.gz arch/arm64/boot/dts/qcom/sdm845-xiaomi-dipper.dtb > Image.gz-dtb
```

> **Note**: Make sure the patched `qcom_pmi8998_charger.ko` is repacked inside the initramfs (as well as `/lib/modules/6.12.117-dipper/`), because reloading `qcom_pmi8998_charger` at runtime fails with `-EEXIST: Couldn't set wake irq`.
