import React, {
  useState,
  useEffect,
  useReducer,
  useRef,
  useCallback,
} from "react";
import { useNavigate, useLocation } from "react-router-dom";
import { toast } from "react-hot-toast";
import { AnimatePresence, motion } from "framer-motion";

import { Button } from "@/shadcn-bridge/heroui/button";
import {
  refreshSubLinkEnabled,
  subLinkEnabledCached,
  subMenuSeen,
} from "@/api/sub-link";
import {
  leiKwanNavCached,
  leiKwanNavSeen,
  onLeiKwanNav,
  refreshLeiKwanNav,
} from "@/api/leikwan-line";
import {
  Dropdown,
  DropdownTrigger,
  DropdownMenu,
  DropdownItem,
} from "@/shadcn-bridge/heroui/dropdown";
import {
  Modal,
  ModalContent,
  ModalHeader,
  ModalBody,
  ModalFooter,
  useDisclosure,
} from "@/shadcn-bridge/heroui/modal";
import { Input } from "@/shadcn-bridge/heroui/input";
import { BrandLogo } from "@/components/brand-logo";
import { BrandMark, BrandName, Wordmark } from "@/components/brand-mark";
import { useSiteName } from "@/hooks/useSiteName";
import { SidebarUpdateButton } from "@/components/sidebar-update-button";
import { SunFilledIcon, MoonFilledIcon } from "@/components/icons";
import { getMonitorAccess, updatePassword, getStoreStatus } from "@/api";
import { safeLogout } from "@/utils/logout";
import { isRestricted } from "@/utils/session";
import { PROJECT_REPOSITORY_URL, siteConfig } from "@/config/site";
import { useMobileBreakpoint } from "@/hooks/useMobileBreakpoint";
import { getAdminFlag, getSessionName } from "@/utils/session";
import { useThemeContext } from "@/themes/context";
import { usePoweredBadgeClear } from "@/hooks/usePoweredBadgeClear";
import { TelegramFullscreenButton } from "@/components/tg/tg-fullscreen-button";
import {
  isTelegramMode,
  requestAccountSwitch,
  tgLinkedAccounts,
} from "@/utils/tg-webapp";

interface MenuItem {
  path: string;
  label: string;
  icon: React.ReactNode;
  adminOnly?: boolean;
  userOnly?: boolean;
  restrictedAccessible?: boolean;
  group?: "product";
}

interface PasswordForm {
  newUsername: string;
  currentPassword: string;
  newPassword: string;
  confirmPassword: string;
}

const POWERED_BADGE_VISIBILITY_KEY = "flvx_powered_badge_visible";
const POWERED_BADGE_VISIBILITY_EVENT = "flvxPoweredBadgeVisibilityChanged";

export default function AdminLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const navigate = useNavigate();
  const location = useLocation();
  const siteName = useSiteName();
  const { isOpen, onOpen, onOpenChange } = useDisclosure();

  const [mobileMenuVisible, setMobileMenuVisible] = useState(false);
  const [isCollapsed, setIsCollapsed] = useState(
    () => localStorage.getItem("sidebar_collapsed") === "true",
  );
  const [username, setUsername] = useState("");
  const [isAdmin, setIsAdmin] = useState(false);
  const [monitorAllowed, setMonitorAllowed] = useState<boolean | null>(null);
  const [monitorAccessReason, setMonitorAccessReason] = useState<string | null>(
    null,
  );
  const [passwordLoading, setPasswordLoading] = useState(false);
  const [passwordForm, setPasswordForm] = useState<PasswordForm>({
    newUsername: "",
    currentPassword: "",
    newPassword: "",
    confirmPassword: "",
  });
  const { effectiveMode, setMode } = useThemeContext();
  const isMobile = useMobileBreakpoint();
  const restricted = isRestricted();
  const [storeEnabled, setStoreEnabled] = useState(true);
  const [poweredBadgeVisible, setPoweredBadgeVisible] = useState(
    () => localStorage.getItem(POWERED_BADGE_VISIBILITY_KEY) !== "false",
  );
  const [, forceUpdate] = useReducer((x: number) => x + 1, 0);
  const mainRef = useRef<HTMLElement | null>(null);
  const getMain = useCallback(() => mainRef.current, []);
  const poweredBadgeClear = usePoweredBadgeClear(
    getMain,
    poweredBadgeVisible,
    location.pathname,
  );

  useEffect(() => {
    getStoreStatus()
      .then((res) => {
        if (res.code === 0 && res.data) {
          setStoreEnabled(!!res.data.enabled);
        } else {
          setStoreEnabled(false);
        }
      })
      .catch(() => setStoreEnabled(false));
    const handlePaymentChange = () => forceUpdate();
    const handleConfigUpdate = () => forceUpdate();
    const handleStoreEnabledChanged = (e: Event) => {
      const detail = (e as CustomEvent).detail;

      setStoreEnabled(!!detail.enabled);
    };

    // 监听 storage 事件（其他标签页修改 localStorage 时触发）
    const handleStorageChange = (e: StorageEvent) => {
      if (e.key === "vite_config_payment_enabled") {
        const enabled = e.newValue !== "false";

        setStoreEnabled(enabled);
      }
    };

    window.addEventListener("paymentEnabledChanged", handlePaymentChange);
    window.addEventListener("configUpdated", handleConfigUpdate);
    window.addEventListener("storeEnabledChanged", handleStoreEnabledChanged);
    window.addEventListener("storage", handleStorageChange);

    return () => {
      window.removeEventListener("paymentEnabledChanged", handlePaymentChange);
      window.removeEventListener("configUpdated", handleConfigUpdate);
      window.removeEventListener(
        "storeEnabledChanged",
        handleStoreEnabledChanged,
      );
      window.removeEventListener("storage", handleStorageChange);
    };
  }, []);

  useEffect(() => {
    const syncPoweredBadgePreference = () => {
      setPoweredBadgeVisible(
        localStorage.getItem(POWERED_BADGE_VISIBILITY_KEY) !== "false",
      );
    };

    window.addEventListener(
      POWERED_BADGE_VISIBILITY_EVENT,
      syncPoweredBadgePreference,
    );
    window.addEventListener("storage", syncPoweredBadgePreference);

    return () => {
      window.removeEventListener(
        POWERED_BADGE_VISIBILITY_EVENT,
        syncPoweredBadgePreference,
      );
      window.removeEventListener("storage", syncPoweredBadgePreference);
    };
  }, []);

  // 菜单项配置
  const menuItems: MenuItem[] = [
    {
      path: "/dashboard",
      label: "主页",
      restrictedAccessible: true,
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path d="M10.707 2.293a1 1 0 00-1.414 0l-7 7a1 1 0 001.414 1.414L4 10.414V17a1 1 0 001 1h2a1 1 0 001-1v-2a1 1 0 011-1h2a1 1 0 011 1v2a1 1 0 001 1h2a1 1 0 001-1v-6.586l.293.293a1 1 0 001.414-1.414l-7-7z" />
        </svg>
      ),
    },
    {
      path: "/forward",
      label: "转发",
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path
            clipRule="evenodd"
            d="M3 17a1 1 0 011-1h12a1 1 0 110 2H4a1 1 0 01-1-1zm3.293-7.707a1 1 0 011.414 0L9 10.586V3a1 1 0 112 0v7.586l1.293-1.293a1 1 0 111.414 1.414l-3 3a1 1 0 01-1.414 0l-3-3a1 1 0 010-1.414z"
            fillRule="evenodd"
          />
        </svg>
      ),
    },
    {
      path: "/tunnel",
      label: "隧道",
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path
            clipRule="evenodd"
            d="M12.586 4.586a2 2 0 112.828 2.828l-3 3a2 2 0 01-2.828 0 1 1 0 00-1.414 1.414 4 4 0 005.656 0l3-3a4 4 0 00-5.656-5.656l-1.5 1.5a1 1 0 101.414 1.414l1.5-1.5zm-5 5a2 2 0 012.828 0 1 1 0 101.414-1.414 4 4 0 00-5.656 0l-3 3a4 4 0 105.656 5.656l1.5-1.5a1 1 0 10-1.414-1.414l-1.5 1.5a2 2 0 11-2.828-2.828l3-3z"
            fillRule="evenodd"
          />
        </svg>
      ),
      adminOnly: true,
    },
    {
      path: "/leikwan",
      label: "利群汇聚",
      // Plan 270: admins + users with an active 利群 grant (filtered below).
      icon: (
        <svg
          aria-hidden="true"
          className="w-5 h-5"
          fill="none"
          stroke="currentColor"
          viewBox="0 0 24 24"
        >
          <path
            d="M4 7h4m8 0h4M4 17h4m8 0h4M8 7v10m8-10v10M8 12h8"
            strokeLinecap="round"
            strokeLinejoin="round"
            strokeWidth={2}
          />
          <circle cx="3" cy="7" r="1" />
          <circle cx="21" cy="7" r="1" />
          <circle cx="3" cy="17" r="1" />
          <circle cx="21" cy="17" r="1" />
        </svg>
      ),
    },
    {
      path: "/landing",
      // Plan 327: 落地 → 我的节点 (path unchanged, old links keep working).
      label: "我的节点",
      icon: (
        <svg
          aria-hidden="true"
          className="w-5 h-5"
          fill="none"
          stroke="currentColor"
          strokeWidth={1.8}
          viewBox="0 0 24 24"
        >
          <path
            d="M12 3v12m-4-4 4 4 4-4M5 15v5h14v-5"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
      ),
    },
    {
      path: "/sub",
      label: "订阅",
      icon: (
        <svg
          aria-hidden="true"
          className="w-5 h-5"
          fill="none"
          stroke="currentColor"
          strokeWidth={1.8}
          viewBox="0 0 24 24"
        >
          <path
            d="M5 5a14 14 0 0 1 14 14M5 11a8 8 0 0 1 8 8"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
          <circle cx="6" cy="18" fill="currentColor" r="1.6" stroke="none" />
        </svg>
      ),
    },
    {
      path: "/node",
      // Plan 327: 节点 → 服务器 (path unchanged).
      label: "服务器",
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path
            clipRule="evenodd"
            d="M3 3a1 1 0 000 2v8a2 2 0 002 2h2.586l-1.293 1.293a1 1 0 101.414 1.414L10 15.414l2.293 2.293a1 1 0 001.414-1.414L12.414 15H15a2 2 0 002-2V5a1 1 0 100-2H3zm11.707 4.707a1 1 0 00-1.414-1.414L10 9.586 8.707 8.293a1 1 0 00-1.414 0l-2 2a1 1 0 101.414 1.414L8 10.414l1.293 1.293a1 1 0 001.414 0l4-4z"
            fillRule="evenodd"
          />
        </svg>
      ),
      adminOnly: true,
    },
    {
      path: "/tls",
      label: "TLS",
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path
            clipRule="evenodd"
            d="M10 2a6 6 0 00-6 6v2.09A2 2 0 003 12v5a2 2 0 002 2h10a2 2 0 002-2v-5a2 2 0 00-1-1.73V8a6 6 0 00-6-6zm4 8V8a4 4 0 00-8 0v2h8zm-4 3a1 1 0 00-1 1v2a1 1 0 102 0v-2a1 1 0 00-1-1z"
            fillRule="evenodd"
          />
        </svg>
      ),
    },
    {
      path: "/monitor",
      label: "监控",
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path
            clipRule="evenodd"
            d="M3 3a1 1 0 000 2v11a1 1 0 001 1h13a1 1 0 100-2H5V5a1 1 0 00-1-1H3zm13.707 4.293a1 1 0 00-1.414 0L12 10.586 10.707 9.293a1 1 0 00-1.414 0L7 11.586l-1.293-1.293a1 1 0 10-1.414 1.414l2 2a1 1 0 001.414 0L10 11.414l1.293 1.293a1 1 0 001.414 0l3-3a1 1 0 000-1.414z"
            fillRule="evenodd"
          />
        </svg>
      ),
    },
    {
      // Plan 321: 线路监测 is its own entry (admins edit, users read-only).
      path: "/node-monitor",
      label: "线路监测",
      icon: (
        <svg
          aria-hidden="true"
          className="w-5 h-5"
          fill="none"
          stroke="currentColor"
          strokeWidth={1.9}
          viewBox="0 0 24 24"
        >
          <path
            d="M3 12h4l2.5-6 4 12 2.5-6H21"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
      ),
    },
    {
      path: "/user",
      label: "用户",
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path d="M9 6a3 3 0 11-6 0 3 3 0 016 0zM17 6a3 3 0 11-6 0 3 3 0 016 0zM12.93 17c.046-.327.07-.66.07-1a6.97 6.97 0 00-1.5-4.33A5 5 0 0119 16v1h-6.07zM6 11a5 5 0 015 5v1H1v-1a5 5 0 015-5z" />
        </svg>
      ),
      adminOnly: true,
    },
    {
      path: "/group",
      label: "分组",
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path d="M10 2a3 3 0 100 6 3 3 0 000-6zM4 9a3 3 0 100 6 3 3 0 000-6zm12 0a3 3 0 100 6 3 3 0 000-6M4 16a2 2 0 00-2 2h4a2 2 0 00-2-2zm12 0a2 2 0 00-2 2h4a2 2 0 00-2-2zm-6 0a2 2 0 00-2 2h4a2 2 0 00-2-2z" />
        </svg>
      ),
      adminOnly: true,
    },
    {
      path: "/panel-sharing",
      label: "共享",
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path d="M15 8a3 3 0 10-2.977-2.63l-4.94 2.47a3 3 0 100 4.319l4.94 2.47a3 3 0 10.895-1.789l-4.94-2.47a3.027 3.027 0 000-.74l4.94-2.47C13.456 7.68 14.19 8 15 8z" />
        </svg>
      ),
      adminOnly: true,
    },
    {
      path: "/shop",
      group: "product",
      label: "商城",
      restrictedAccessible: true,
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path d="M3 1a1 1 0 000 2h1.22l.305 1.222a.997.997 0 00.01.042l1.358 5.43-.893.892C3.74 11.846 4.632 14 6.414 14H15a1 1 0 000-2H6.414l1-1H14a1 1 0 00.894-.553l3-6A1 1 0 0017 3H6.28l-.31-1.243A1 1 0 005 1H3zM16 16.5a1.5 1.5 0 11-3 0 1.5 1.5 0 013 0zM6.5 18a1.5 1.5 0 100-3 1.5 1.5 0 000 3z" />
        </svg>
      ),
    },
    {
      path: "/admin/plans",
      group: "product",
      label: "套餐",
      icon: (
        <svg
          className="w-5 h-5"
          fill="none"
          stroke="currentColor"
          strokeWidth={2}
          viewBox="0 0 24 24"
        >
          <path d="M9 12l2 2 4-4" />
          <circle cx="12" cy="12" r="9" />
        </svg>
      ),
      adminOnly: true,
    },
    {
      path: "/admin/orders",
      group: "product",
      label: "订单",
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path
            clipRule="evenodd"
            d="M4 4a2 2 0 012-2h4.586A2 2 0 0112 2.586L15.414 6A2 2 0 0116 7.414V16a2 2 0 01-2 2H6a2 2 0 01-2-2V4zm2 6a1 1 0 011-1h6a1 1 0 110 2H7a1 1 0 01-1-1zm1 3a1 1 0 100 2h6a1 1 0 100-2H7z"
            fillRule="evenodd"
          />
        </svg>
      ),
      adminOnly: true,
    },
    {
      path: "/admin/payment",
      group: "product",
      label: "支付",
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path d="M4 4a2 2 0 00-2 2v1h16V6a2 2 0 00-2-2H4z" />
          <path
            clipRule="evenodd"
            d="M18 9H2v5a2 2 0 002 2h12a2 2 0 002-2V9zM4 13a1 1 0 011-1h1a1 1 0 110 2H5a1 1 0 01-1-1zm5-1a1 1 0 100 2h1a1 1 0 100-2H9z"
            fillRule="evenodd"
          />
        </svg>
      ),
      adminOnly: true,
    },

    {
      path: "/config",
      label: "设置",
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path
            clipRule="evenodd"
            d="M11.49 3.17c-.38-1.56-2.6-1.56-2.98 0a1.532 1.532 0 01-2.286.948c-1.372-.836-2.942.734-2.106 2.106.54.886.061 2.042-.947 2.287-1.561.379-1.561 2.6 0 2.978a1.532 1.532 0 01.947 2.287c-.836 1.372.734 2.942 2.106 2.106a1.532 1.532 0 012.287.947c.379 1.561 2.6 1.561 2.978 0a1.533 1.533 0 012.287-.947c1.372.836 2.942-.734 2.106-2.106a1.533 1.533 0 01.947-2.287c1.561-.379 1.561-2.6 0-2.978a1.532 1.532 0 01-.947-2.287c.836-1.372-.734-2.942-2.106-2.106a1.532 1.532 0 01-2.287-.947zM10 13a3 3 0 100-6 3 3 0 000 6z"
            fillRule="evenodd"
          />
        </svg>
      ),
      adminOnly: true,
    },
    {
      path: "/myhome",
      group: "product",
      label: "套餐/订单",
      restrictedAccessible: true,
      userOnly: true,
      icon: (
        <svg className="w-5 h-5" fill="currentColor" viewBox="0 0 20 20">
          <path
            clipRule="evenodd"
            d="M5 3a2 2 0 00-2 2v10a2 2 0 002 2h10a2 2 0 002-2V5a2 2 0 00-2-2H5zm0 2h10v7h-2l-1 2H8l-1-2H5V5z"
            fillRule="evenodd"
          />
        </svg>
      ),
    },
  ];

  useEffect(() => {
    // 获取用户信息
    const name = getSessionName() || "Admin";
    const adminFlag = getAdminFlag();

    setUsername(name);
    setIsAdmin(adminFlag);

    // Monitor permission is not strictly role-based; non-admin users may be
    // granted access explicitly. Fetch a lightweight capability flag so we can
    // avoid a confusing 403 navigation.
    let cancelled = false;

    if (adminFlag) {
      setMonitorAllowed(true);
      setMonitorAccessReason(null);

      return () => {
        cancelled = true;
      };
    }

    (async () => {
      try {
        const res = await getMonitorAccess();

        if (cancelled) return;
        if (res.code === 0 && res.data) {
          setMonitorAllowed(Boolean(res.data.allowed));
          setMonitorAccessReason(
            res.data.allowed ? null : res.data.reason || null,
          );

          return;
        }
        // Fail open to preserve legacy navigation behavior.
        setMonitorAllowed(true);
        setMonitorAccessReason(null);
      } catch {
        if (cancelled) return;
        setMonitorAllowed(true);
        setMonitorAccessReason(null);
      }
    })();

    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    if (!isMobile) {
      setMobileMenuVisible(false);
    }
  }, [isMobile]);

  // 退出登录
  // Plan 417: inside Telegram there is no 退出登录 (it would log straight
  // back in); 切换账号 when this Telegram owns several accounts.
  const tgMode = isTelegramMode();
  const tgMulti = tgMode && tgLinkedAccounts().length > 1;
  const handleLogout = () => {
    safeLogout();
    navigate("/");
  };

  // 切换移动端菜单
  const toggleMobileMenu = () => {
    setMobileMenuVisible(!mobileMenuVisible);
  };

  // 隐藏移动端菜单
  const hideMobileMenu = () => {
    setMobileMenuVisible(false);
  };

  // 切换折叠状态
  const toggleCollapse = () => {
    const newCollapsed = !isCollapsed;

    setIsCollapsed(newCollapsed);
    localStorage.setItem("sidebar_collapsed", newCollapsed.toString());
  };

  // 菜单点击处理
  const handleMenuClick = (path: string) => {
    if (!isAdmin && path === "/shop" && !storeEnabled) {
      toast.error("商城已关闭，仅支持手动分配");

      return;
    }
    if (restricted) {
      const item = menuItems.find((m) => m.path === path);

      if (item && !item.restrictedAccessible) {
        toast.error("请先购买套餐恢复全部功能");

        return;
      }
    }
    if (path === "/monitor" && monitorAllowed !== true) {
      if (monitorAllowed == null) {
        toast("正在检查监控权限，请稍后重试");

        return;
      }

      const hint =
        monitorAccessReason === "need_admin_grant"
          ? "暂无监控权限，请联系管理员在用户页面授予监控权限"
          : "暂无监控权限，请联系管理员授权";

      toast.error(hint);

      return;
    }

    navigate(path);
    if (isMobile) {
      hideMobileMenu();
    }
  };

  // 密码表单验证
  const validatePasswordForm = (): boolean => {
    if (!passwordForm.newUsername.trim()) {
      toast.error("请输入新用户名");

      return false;
    }
    if (passwordForm.newUsername.length < 3) {
      toast.error("用户名长度至少3位");

      return false;
    }
    if (!passwordForm.currentPassword) {
      toast.error("请输入当前密码");

      return false;
    }
    if (!passwordForm.newPassword) {
      toast.error("请输入新密码");

      return false;
    }
    if (passwordForm.newPassword.length < 6) {
      toast.error("新密码长度不能少于6位");

      return false;
    }
    if (passwordForm.newPassword !== passwordForm.confirmPassword) {
      toast.error("两次输入密码不一致");

      return false;
    }

    return true;
  };

  // 提交密码修改
  const handlePasswordSubmit = async () => {
    if (!validatePasswordForm()) return;

    setPasswordLoading(true);
    try {
      const response = await updatePassword(passwordForm);

      if (response.code === 0) {
        toast.success("密码修改成功，请重新登录");
        onOpenChange();
        handleLogout();
      } else {
        toast.error(response.msg || "密码修改失败");
      }
    } catch {
      toast.error("修改密码时发生错误");
    } finally {
      setPasswordLoading(false);
    }
  };

  // 归零密码表单
  const resetPasswordForm = () => {
    setPasswordForm({
      newUsername: "",
      currentPassword: "",
      newPassword: "",
      confirmPassword: "",
    });
  };

  // 纯 localStorage 读取，事件触发 forceUpdate 后自动重新计算
  const isPaymentEnabled = (() => {
    try {
      const cached = localStorage.getItem("vite_config_payment_enabled");

      if (cached !== null) return cached !== "false";
    } catch {}

    return true;
  })();

  // Plan 185: 订阅 menu — hidden when the admin switched it off, 「新」 until opened once.
  const [subEnabled, setSubEnabled] = useState(subLinkEnabledCached);
  const [subSeen, setSubSeen] = useState(subMenuSeen);
  // Plan 270: 「利群汇聚」 for users with an active grant; 「新」 until opened.
  const [leikwanNav, setLeikwanNav] = useState(leiKwanNavCached);
  // Plan 415: the im.gamer App shows the same menu as a browser (plan 294's
  // 「only 利群汇聚」 filter is gone).
  const [leikwanSeen, setLeikwanSeen] = useState(leiKwanNavSeen);

  useEffect(() => {
    void refreshLeiKwanNav().then(setLeikwanNav);

    return onLeiKwanNav(() => {
      setLeikwanNav(leiKwanNavCached());
      setLeikwanSeen(leiKwanNavSeen());
    });
  }, []);

  useEffect(() => {
    void refreshSubLinkEnabled().then(setSubEnabled);
    const onSeen = () => setSubSeen(true);
    const onSwitch = () => setSubEnabled(subLinkEnabledCached());

    window.addEventListener("flvxSubLinkSeen", onSeen);
    window.addEventListener("flvxSubLinkSwitch", onSwitch);

    return () => {
      window.removeEventListener("flvxSubLinkSeen", onSeen);
      window.removeEventListener("flvxSubLinkSwitch", onSwitch);
    };
  }, []);

  const filteredMenuItems = menuItems.filter(
    (item) =>
      !(item.adminOnly && !isAdmin) &&
      !(item.userOnly && isAdmin) &&
      item.path !== "/tls" &&
      !(item.path === "/sub" && !subEnabled) &&
      !(item.path === "/leikwan" && !isAdmin && !leikwanNav) &&
      !(item.path === "/monitor" && monitorAllowed !== true) &&
      !(item.path === "/shop" && !isAdmin && !storeEnabled) &&
      !(
        !isPaymentEnabled &&
        [
          "/shop",
          "/admin/plans",
          "/admin/orders",
          "/admin/payment",
          "/myhome",
        ].includes(item.path)
      ),
  );

  return (
    <div
      className={`flvx-luminous-shell flex ${isMobile ? "min-h-screen" : "h-screen"}`}
    >
      {/* 移动端遮罩层 */}
      {isMobile && mobileMenuVisible && (
        <button
          aria-label="关闭菜单"
          className="fixed inset-0 backdrop-blur-sm bg-white/50 dark:bg-black/30 z-40"
          type="button"
          onClick={hideMobileMenu}
        />
      )}

      {/* 左侧菜单栏 */}
      <aside
        className={`
        ${isMobile ? "fixed" : "relative"} 
        ${isMobile && !mobileMenuVisible ? "-translate-x-full" : "translate-x-0"}
        ${isCollapsed ? "w-[76px]" : "w-[236px]"}
        flvx-luminous-sidebar bg-white/70 dark:bg-black/60 backdrop-blur-2xl
        shadow-lg 
        border-r border-gray-200 dark:border-gray-600
        z-50 
        transition-all duration-300 ease-in-out
        flex flex-col
        ${isMobile ? "h-screen" : "h-full"}
        ${isMobile ? "top-0 left-0" : ""}
      `}
      >
        {/* Logo 区域 */}
        <div className="px-4 h-20 flex items-center justify-center overflow-hidden whitespace-nowrap box-border">
          <div className="flex-shrink-0 flex items-center justify-center w-12">
            <BrandLogo size={42} />
          </div>
          <div
            className={`transition-all duration-300 overflow-hidden ${isCollapsed ? "max-w-0 opacity-0 ml-0" : "max-w-[130px] opacity-100 ml-3"}`}
          >
            <a
              className="flex items-center text-base font-bold overflow-hidden whitespace-nowrap text-ellipsis transition-colors cursor-pointer no-underline text-foreground hover:text-primary-600 dark:hover:text-primary-300"
              href="/dashboard"
              title="返回首页"
            >
              <BrandName
                className="brand-ink text-[19px]"
                name={siteName}
                textClassName="truncate"
              />
            </a>
          </div>
        </div>

        {/* 菜单导航 */}
        <nav className="flvx-hide-scrollbar flex-1 px-3 py-4 overflow-y-auto overflow-x-hidden">
          <ul className="space-y-1">
            {filteredMenuItems.map((item, index) => {
              const isActive = location.pathname === item.path;
              const isMonitor = item.path === "/monitor";
              const isMonitorBlocked = isMonitor && monitorAllowed !== true;
              const isRestrictedBlocked =
                restricted && !item.restrictedAccessible;
              const isStoreBlocked =
                !isAdmin && item.path === "/shop" && !storeEnabled;
              const isBlocked =
                isMonitorBlocked || isRestrictedBlocked || isStoreBlocked;
              const startsProductGroup =
                item.group === "product" &&
                filteredMenuItems[index - 1]?.group !== "product";

              return (
                <React.Fragment key={item.path}>
                  {startsProductGroup && !isCollapsed && (
                    <li className="px-3 pt-3 pb-1 text-[11px] font-semibold uppercase tracking-normal text-gray-400 dark:text-gray-500">
                      商品管理
                    </li>
                  )}
                  <li>
                    <motion.button
                      aria-disabled={isBlocked}
                      className={`
                       w-full flex items-center p-1 rounded-lg text-left
                       relative min-h-[20px] overflow-hidden transition-colors
                       ${item.group === "product" && !isCollapsed ? "pl-4" : ""}
                       ${isBlocked ? "opacity-40 cursor-not-allowed" : ""}
                       ${
                         isActive
                           ? "text-primary-600 dark:text-primary-300"
                           : isBlocked
                             ? "text-gray-400 dark:text-gray-500"
                             : "text-gray-700 dark:text-gray-200"
                       }
                      `}
                      title={
                        isCollapsed
                          ? isMonitorBlocked
                            ? `${item.label} (无权限)`
                            : isRestrictedBlocked
                              ? `${item.label} (请先购买套餐)`
                              : isStoreBlocked
                                ? `${item.label} (商城已关闭)`
                                : item.label
                          : undefined
                      }
                      transition={{ duration: 0.15 }}
                      onClick={() => handleMenuClick(item.path)}
                    >
                      {isActive && (
                        <motion.div
                          className="absolute inset-0 rounded-lg bg-primary-100 dark:bg-primary-600/20"
                          layoutId="sidebar-active"
                          transition={{
                            type: "spring",
                            stiffness: 380,
                            damping: 30,
                          }}
                        />
                      )}
                      {!isActive && (
                        <motion.div
                          className="absolute inset-0 rounded-lg bg-gray-100 dark:bg-gray-900 opacity-0"
                          transition={{ duration: 0.15 }}
                          whileHover={{ opacity: 1 }}
                        />
                      )}
                      <div className="flex-shrink-0 w-8 h-8 flex items-center justify-center relative z-10">
                        {item.icon}
                      </div>
                      <div
                        className={`transition-all duration-300 overflow-hidden flex items-center ${isCollapsed ? "max-w-0 opacity-0 ml-0" : "max-w-[200px] opacity-100 ml-2"}`}
                      >
                        <span className="font-medium text-sm relative z-10 whitespace-nowrap">
                          {item.label}
                        </span>
                        {item.path === "/sub" && !subSeen && (
                          <span className="relative z-10 ml-2 rounded-md bg-amber-500/15 px-1.5 text-[10.5px] font-bold leading-[18px] text-amber-700 dark:bg-amber-400/15 dark:text-amber-300">
                            新
                          </span>
                        )}
                        {item.path === "/leikwan" &&
                          !isAdmin &&
                          !leikwanSeen && (
                            <span className="relative z-10 ml-2 rounded-md bg-green-500/15 px-1.5 text-[10.5px] font-bold leading-[18px] text-green-700 dark:bg-green-400/15 dark:text-green-300">
                              新
                            </span>
                          )}
                      </div>
                    </motion.button>
                  </li>
                </React.Fragment>
              );
            })}
          </ul>
        </nav>

        {/* 底部版权信息 */}
        <div className="px-5 py-2 pb-4 mt-auto flex-shrink-0 overflow-hidden whitespace-nowrap box-border">
          <div className="flex items-center gap-2">
            {isMobile && (
              <span className="text-xs text-gray-500 dark:text-gray-400">
                v{siteConfig.version}
              </span>
            )}
            {!isMobile && (
              <SidebarUpdateButton
                collapsed={isCollapsed}
                fallbackVersion={siteConfig.version}
                isAdmin={isAdmin}
              />
            )}

            {/* 桌面端折叠按钮 */}
            {!isMobile && (
              <Button
                isIconOnly
                className="flex-shrink-0 text-gray-800 dark:text-gray-800 hover:text-gray-600 min-w-0 w-6 h-6 rounded-full ml-auto bg-gray-200 dark:bg-white dark:hover:text-gray-600"
                size="sm"
                variant="flat"
                onPress={toggleCollapse}
              >
                {isCollapsed ? (
                  <span className="text-xl">⮞</span>
                ) : (
                  <span className="text-xl">⮜</span>
                )}
              </Button>
            )}
          </div>
        </div>
      </aside>

      {/* 主内容区域 */}
      <div
        className={`flex flex-col flex-1 ${isMobile ? "min-h-0" : "h-full overflow-hidden"}`}
      >
        {/* 顶部导航栏 */}
        <header className="flvx-luminous-topbar bg-white/80 dark:bg-black/70 shadow-sm border-b border-gray-200/80 dark:border-gray-600/60 h-14 flex items-center px-4 lg:px-6 relative z-10 backdrop-blur-xl">
          {/* 左侧：菜单按钮 */}
          <div className="flex items-center gap-4">
            {isMobile && (
              <Button
                isIconOnly
                className="lg:hidden"
                variant="flat"
                onPress={toggleMobileMenu}
              >
                <svg
                  className="w-6 h-6"
                  fill="none"
                  stroke="currentColor"
                  viewBox="0 0 24 24"
                >
                  <path
                    d="M4 6h16M4 12h16M4 18h16"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    strokeWidth={2}
                  />
                </svg>
              </Button>
            )}
          </div>

          {/* 右侧：用户菜单 */}
          <div className="ml-auto flex items-center gap-1">
            {/* 用户菜单 */}
            {/* Plan 417: Telegram 桌面版 「全屏」 */}
            <TelegramFullscreenButton className="text-foreground" />
            <Dropdown placement="bottom-end">
              <DropdownTrigger>
                <Button
                  className="text-sm font-medium text-foreground"
                  variant="light"
                >
                  {username}
                  <svg
                    className="w-4 h-4 ml-1"
                    fill="currentColor"
                    viewBox="0 0 20 20"
                  >
                    <path
                      clipRule="evenodd"
                      d="M5.293 7.293a1 1 0 011.414 0L10 10.586l3.293-3.293a1 1 0 111.414 1.414l-4 4a1 1 0 01-1.414 0l-4-4a1 1 0 010-1.414z"
                      fillRule="evenodd"
                    />
                  </svg>
                </Button>
              </DropdownTrigger>
              <DropdownMenu aria-label="用户菜单">
                <DropdownItem
                  key="change-password"
                  startContent={
                    <svg
                      className="w-4 h-4"
                      fill="currentColor"
                      viewBox="0 0 20 20"
                    >
                      <path
                        clipRule="evenodd"
                        d="M18 8a6 6 0 01-7.743 5.743L10 14l-1 1-1 1H6v2H2v-4l4.257-4.257A6 6 0 1118 8zm-6-4a1 1 0 100 2 2 2 0 012 2 1 1 0 102 0 4 4 0 00-4-4z"
                        fillRule="evenodd"
                      />
                    </svg>
                  }
                  onPress={onOpen}
                >
                  修改密码
                </DropdownItem>
                {!tgMode ? (
                  <DropdownItem
                    key="logout"
                    className="text-danger"
                    color="danger"
                    startContent={
                      <svg
                        className="w-4 h-4"
                        fill="currentColor"
                        viewBox="0 0 20 20"
                      >
                        <path
                          clipRule="evenodd"
                          d="M3 3a1 1 0 00-1 1v12a1 1 0 102 0V4a1 1 0 00-1-1zm10.293 9.293a1 1 0 001.414 1.414l3-3a1 1 0 000-1.414l-3-3a1 1 0 10-1.414 1.414L14.586 9H7a1 1 0 100 2h7.586l-1.293 1.293z"
                          fillRule="evenodd"
                        />
                      </svg>
                    }
                    onPress={handleLogout}
                  >
                    退出登录
                  </DropdownItem>
                ) : tgMulti ? (
                  <DropdownItem key="tg-switch" onPress={requestAccountSwitch}>
                    切换账号
                  </DropdownItem>
                ) : null}
              </DropdownMenu>
            </Dropdown>
            {/* 主题切换按钮 */}
            <Button
              isIconOnly
              className="text-foreground"
              size="sm"
              variant="light"
              onPress={() =>
                setMode(effectiveMode === "dark" ? "light" : "dark")
              }
            >
              {effectiveMode === "dark" ? (
                <SunFilledIcon size={16} />
              ) : (
                <MoonFilledIcon size={16} />
              )}
            </Button>
          </div>
        </header>

        {/* 主内容 */}
        <main
          ref={mainRef}
          className="flvx-luminous-main flex-1 overflow-y-auto"
        >
          <AnimatePresence mode="wait">
            <motion.div
              key={location.pathname}
              animate={{ opacity: 1, y: 0 }}
              className="h-full"
              exit={{ opacity: 0, y: -6 }}
              initial={{ opacity: 0, y: 10 }}
              transition={{ duration: 0.22, ease: [0.25, 0.46, 0.45, 0.94] }}
            >
              {children}
              {/* Room after the page so the fixed Powered-by badge never
                  covers the last row (e.g. the 24 h chart axis) once
                  scrolled to the bottom. */}
              {poweredBadgeVisible && (
                <div aria-hidden="true" className="h-11" />
              )}
            </motion.div>
          </AnimatePresence>
        </main>
      </div>

      {poweredBadgeVisible && poweredBadgeClear && (
        <div aria-label="Powered by im.gamer" className="flvx-powered-badge">
          Powered by{" "}
          <a
            className="imgamer-powered-link"
            href={PROJECT_REPOSITORY_URL}
            rel="noopener noreferrer"
            target="_blank"
          >
            <BrandMark size={14} />
            <Wordmark />
          </a>
        </div>
      )}

      {/* 修改密码弹窗 */}
      <Modal
        backdrop="blur"
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full rounded-2xl overflow-hidden",
        }}
        isOpen={isOpen}
        placement="center"
        scrollBehavior="outside"
        size="2xl"
        onOpenChange={() => {
          onOpenChange();
          resetPasswordForm();
        }}
      >
        <ModalContent>
          {(onClose: () => void) => (
            <>
              <ModalHeader className="flex flex-col gap-1">
                修改密码
              </ModalHeader>
              <ModalBody>
                <div className="space-y-4">
                  <Input
                    label="新用户名"
                    placeholder="请输入新用户名（至少3位）"
                    value={passwordForm.newUsername}
                    variant="bordered"
                    onChange={(e: React.ChangeEvent<HTMLInputElement>) =>
                      setPasswordForm((prev) => ({
                        ...prev,
                        newUsername: e.target.value,
                      }))
                    }
                  />
                  <Input
                    label="当前密码"
                    placeholder="请输入当前密码"
                    type="password"
                    value={passwordForm.currentPassword}
                    variant="bordered"
                    onChange={(e: React.ChangeEvent<HTMLInputElement>) =>
                      setPasswordForm((prev) => ({
                        ...prev,
                        currentPassword: e.target.value,
                      }))
                    }
                  />
                  <Input
                    label="新密码"
                    placeholder="请输入新密码（至少6位）"
                    type="password"
                    value={passwordForm.newPassword}
                    variant="bordered"
                    onChange={(e: React.ChangeEvent<HTMLInputElement>) =>
                      setPasswordForm((prev) => ({
                        ...prev,
                        newPassword: e.target.value,
                      }))
                    }
                  />
                  <Input
                    label="确认密码"
                    placeholder="请再次输入新密码"
                    type="password"
                    value={passwordForm.confirmPassword}
                    variant="bordered"
                    onChange={(e: React.ChangeEvent<HTMLInputElement>) =>
                      setPasswordForm((prev) => ({
                        ...prev,
                        confirmPassword: e.target.value,
                      }))
                    }
                  />
                </div>
              </ModalBody>
              <ModalFooter>
                <Button color="default" variant="flat" onPress={onClose}>
                  取消
                </Button>
                <Button
                  color="primary"
                  isLoading={passwordLoading}
                  onPress={handlePasswordSubmit}
                >
                  确定
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>
    </div>
  );
}
