"use client";

import { useEffect, useState } from "react";
import Nav from "@/components/Nav";
import { api } from "@/lib/api";
import { useAuth, roleAtLeast } from "@/lib/auth";
import { useI18n } from "@/lib/i18n";
import { useToast } from "@/components/Toast";
import type { AppSettings } from "@/lib/types";

export default function SettingsPage() {
  const { t } = useI18n();
  const { user, ready } = useAuth();
  const toast = useToast();
  const isAdmin = roleAtLeast(user?.role, "admin");

  const [settings, setSettings] = useState<AppSettings | null>(null);
  const [url, setUrl] = useState("");
  const [testing, setTesting] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!ready || !isAdmin) return;
    api
      .getSettings()
      .then((s) => {
        setSettings(s);
        setUrl(s.prometheus_url);
      })
      .catch((e) => toast.error(e.message));
  }, [ready, isAdmin]);

  // A short line under the field explaining where the current value comes from
  // and what the state means.
  function sourceHint(s: AppSettings): string {
    if (s.prometheus_source === "env") return t("settings.sourceEnv");
    if (!s.prometheus_url) return s.prometheus_source === "db" ? t("settings.sourceOff") : t("settings.sourceNone");
    return t("settings.sourceOn");
  }

  async function testConnection() {
    const u = url.trim();
    if (!u || testing) return;
    setTesting(true);
    try {
      const r = await api.testPrometheus(u);
      if (r.ok) toast.success(t("settings.testOk"));
      else toast.error(t("settings.testFail") + (r.error || ""));
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setTesting(false);
    }
  }

  async function save() {
    if (saving) return;
    setSaving(true);
    try {
      const s = await api.updateSettings({ prometheus_url: url.trim() });
      setSettings(s);
      setUrl(s.prometheus_url);
      toast.success(t("settings.saved"));
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
      <Nav />
      <div className="container">
        <h1>{t("settings.title")}</h1>

        {ready && !isAdmin ? (
          <div className="panel">
            <p className="muted">{t("settings.needAdmin")}</p>
          </div>
        ) : (
          <div className="panel">
            <h2>{t("settings.promTitle")}</h2>
            <p className="muted" style={{ maxWidth: 640 }}>
              {t("settings.promDesc")}
            </p>
            <div style={{ marginTop: 16 }}>
              <label>{t("settings.promUrl")}</label>
              <div className="row" style={{ alignItems: "flex-start", gap: 8 }}>
                <input
                  type="url"
                  value={url}
                  onChange={(e) => setUrl(e.target.value)}
                  placeholder={t("settings.promPlaceholder")}
                  style={{ flex: 1, minWidth: 280, fontFamily: "var(--font-plex-mono)" }}
                />
                <button type="button" className="ghost" onClick={testConnection} disabled={testing || !url.trim()}>
                  {testing ? t("settings.testing") : t("settings.test")}
                </button>
                <button type="button" onClick={save} disabled={saving}>
                  {saving ? t("settings.saving") : t("settings.save")}
                </button>
              </div>
              {settings && (
                <p className="muted" style={{ marginTop: 8, fontSize: 13 }}>
                  {sourceHint(settings)}
                </p>
              )}
            </div>
          </div>
        )}
      </div>
    </>
  );
}
