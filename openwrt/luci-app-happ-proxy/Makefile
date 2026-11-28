include $(TOPDIR)/rules.mk

PKG_NAME:=luci-app-happ-proxy
PKG_VERSION:=$(if $(HAPP_VERSION),$(HAPP_VERSION),0.2.1)
PKG_RELEASE:=1

include $(INCLUDE_DIR)/package.mk

define Package/luci-app-happ-proxy
  SECTION:=luci
  CATEGORY:=LuCI
  SUBMENU:=3. Applications
  TITLE:=LuCI support for HAPP subscriptions
  DEPENDS:=+happ-proxy +luci-base
  PKGARCH:=all
endef

define Build/Compile
endef

define Package/luci-app-happ-proxy/install
	$(INSTALL_DIR) $(1)/www
	$(CP) ./root/. $(1)/
	$(CP) ./htdocs/. $(1)/www/
endef

define Package/luci-app-happ-proxy/postinst
#!/bin/sh
[ -z "$${IPKG_INSTROOT}" ] || exit 0
rm -f /tmp/luci-indexcache /tmp/luci-indexcache.*
rm -rf /tmp/luci-modulecache
/etc/init.d/rpcd reload >/dev/null 2>&1 || true
exit 0
endef

$(eval $(call BuildPackage,luci-app-happ-proxy))
