include $(TOPDIR)/rules.mk

PKG_NAME:=hpwnr
PKG_VERSION:=1.0.3
PKG_RELEASE:=1

ifeq ($(ARCH),aarch64)
  HPWNR_ARCH:=arm64
  PKG_HASH:=70690e11184ab89ac117d5d1a11b40206c7ce633bff32860c18112f1a1dfcf06
else
  HPWNR_ARCH:=x86_64
  PKG_HASH:=57e448bf9d2a3e6db09378943770f85006b0efb41ef7581e14f17e4eaf331486
endif

PKG_SOURCE:=hpwnr-linux-$(HPWNR_ARCH)
PKG_SOURCE_URL:=https://github.com/Omegaplexx/hpwnr/releases/download/v$(PKG_VERSION)
PKG_BUILD_DIR:=$(BUILD_DIR)/hpwnr-$(PKG_VERSION)

include $(INCLUDE_DIR)/package.mk

define Package/hpwnr
  SECTION:=net
  CATEGORY:=Network
  TITLE:=HAPP subscription decryptor (upstream full binary)
  URL:=https://github.com/Omegaplexx/hpwnr
  DEPENDS:=@(aarch64||x86_64) +ca-bundle
endef

define Package/hpwnr/description
  The unmodified upstream static musl full build, pinned to 1.0.3.
endef

define Build/Prepare
	mkdir -p $(PKG_BUILD_DIR)
	$(CP) $(DL_DIR)/$(PKG_SOURCE) $(PKG_BUILD_DIR)/hpwnr
endef

define Build/Configure
endef

define Build/Compile
endef

define Package/hpwnr/install
	$(INSTALL_DIR) $(1)/usr/bin
	$(INSTALL_BIN) $(PKG_BUILD_DIR)/hpwnr $(1)/usr/bin/
endef

$(eval $(call BuildPackage,hpwnr))
