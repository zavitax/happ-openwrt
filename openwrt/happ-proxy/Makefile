include $(TOPDIR)/rules.mk

PKG_NAME:=happ-proxy
PKG_VERSION:=0.2.1
PKG_RELEASE:=1
PKG_BUILD_DEPENDS:=golang/host
PKG_BUILD_PARALLEL:=1
GO_PKG:=github.com/zavitax/happ-openwrt
GO_PKG_BUILD_PKG:=$(GO_PKG)/cmd/happ-proxy
GO_PKG_LDFLAGS_X:=main.version=$(PKG_VERSION)

include $(INCLUDE_DIR)/package.mk
include $(TOPDIR)/feeds/packages/lang/golang/golang-package.mk

define Package/happ-proxy
  SECTION:=net
  CATEGORY:=Network
  TITLE:=HAPP LAN and localhost subscription proxy
  DEPENDS:=$(GO_ARCH_DEPENDS) +hpwnr +ca-bundle +ucode +ucode-mod-uci +ucode-mod-ubus +rpcd +jsonfilter +jshn
endef

define Package/happ-proxy/description
  Fetch encrypted HAPP subscriptions using the hpwnr helper.
  Serve cached raw, URI and sing-box subscriptions over LAN and loopback HTTP.
endef

define Package/happ-proxy/conffiles
/etc/config/happ
/etc/machine-id
endef

define Build/Prepare
	$(call Build/Prepare/Default)
	$(CP) $(CURDIR)/../../go.mod $(PKG_BUILD_DIR)/
	$(CP) $(CURDIR)/../../cmd $(CURDIR)/../../internal $(PKG_BUILD_DIR)/
endef

define Package/happ-proxy/install
	$(INSTALL_DIR) $(1)/usr/bin
	$(INSTALL_BIN) $(GO_PKG_BUILD_BIN_DIR)/happ-proxy $(1)/usr/bin/
	$(CP) ./files/* $(1)/
	chmod 755 $(1)/etc/init.d/happ-proxy $(1)/usr/libexec/rpcd/happ-proxy $(1)/etc/uci-defaults/90-happ-proxy
	chmod 600 $(1)/etc/config/happ
endef

$(eval $(call GoBinPackage,happ-proxy))
$(eval $(call BuildPackage,happ-proxy))
