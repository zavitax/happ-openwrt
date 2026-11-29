include $(TOPDIR)/rules.mk

PKG_NAME:=happ-proxy
PKG_VERSION:=$(if $(HAPP_VERSION),$(HAPP_VERSION),0.2.1)
PKG_RELEASE:=1

HAPP_SOURCE_DIR ?= $(abspath $(CURDIR)/../..)

happ_go_arch_aarch64 := arm64
happ_go_arch_arm := arm
happ_go_arch_x86_64 := amd64
happ_go_arch_i386 := 386
happ_go_arch_riscv64 := riscv64
happ_go_arch_mips := mips
happ_go_arch_mipsel := mipsle
HAPP_GO_ARCH := $(happ_go_arch_$(ARCH))
HAPP_GO_ARM := $(if $(filter arm_xscale,$(ARCH_PACKAGES)),5,$(if $(filter arm_arm1176jzf-s_vfp,$(ARCH_PACKAGES)),6,7))

include $(INCLUDE_DIR)/package.mk

define Package/happ-proxy
  SECTION:=net
  CATEGORY:=Network
  TITLE:=HAPP LAN and localhost subscription proxy
  DEPENDS:=@(aarch64||x86_64||i386||arm||riscv64||mips||mipsel) +ca-bundle +ucode +ucode-mod-uci +ucode-mod-ubus +rpcd +jsonfilter +jshn +uclient-fetch +(riscv64||mips||mipsel):libgcc
endef

define Package/happ-proxy/description
  Fetch HAPP and HTTPS subscriptions using the separately installed hpwnr helper.
  Serve cached raw, URI and sing-box subscriptions over LAN and loopback HTTP.
endef

define Package/happ-proxy/conffiles
/etc/config/happ
endef

define Build/Prepare
	$(call Build/Prepare/Default)
	$(CP) "$(HAPP_SOURCE_DIR)/go.mod" "$(HAPP_SOURCE_DIR)/cmd" "$(HAPP_SOURCE_DIR)/internal" $(PKG_BUILD_DIR)/
endef

define Build/Configure
endef

define Build/Compile
	test -n "$(HAPP_GO_ARCH)"
	cd $(PKG_BUILD_DIR) && \
		CGO_ENABLED=0 GOOS=linux GOARCH=$(HAPP_GO_ARCH) \
		$(if $(filter arm,$(ARCH)),GOARM=$(HAPP_GO_ARM)) \
		$(if $(filter mips mipsel,$(ARCH)),GOMIPS=softfloat) \
		$(if $(filter i386,$(ARCH)),GO386=sse2) GOTOOLCHAIN=local \
		go build -trimpath -buildvcs=false -ldflags="-s -w -X main.version=$(PKG_VERSION)" \
		-o happ-proxy ./cmd/happ-proxy
endef

define Package/happ-proxy/install
	$(INSTALL_DIR) $(1)/usr/bin
	$(INSTALL_BIN) $(PKG_BUILD_DIR)/happ-proxy $(1)/usr/bin/
	$(CP) ./files/* $(1)/
	chmod 755 $(1)/etc/init.d/happ-proxy $(1)/usr/libexec/rpcd/happ-proxy $(1)/etc/uci-defaults/90-happ-proxy
	chmod 600 $(1)/etc/config/happ
	$(INSTALL_BIN) "$(HAPP_SOURCE_DIR)/scripts/install-hpwnr.sh" $(1)/usr/share/happ-proxy/install-hpwnr
endef

$(eval $(call BuildPackage,happ-proxy))
