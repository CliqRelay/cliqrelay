import { LocalSyncSection, type LocalSyncSectionProps } from "./LocalSyncSection";
import type { ExtensionSettings } from "@/models";

type SettingsViewProps = {
  settings: ExtensionSettings | undefined;
  onUpdate: (payload: Partial<ExtensionSettings>) => void;
  localSync: LocalSyncSectionProps;
};

export function SettingsView({ localSync }: SettingsViewProps) {
  return (
    <div className="flex flex-col gap-4">
      <LocalSyncSection {...localSync} />
    </div>
  );
}
