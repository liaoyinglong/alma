/** Shared persisted PTC toggle. Absence/invalid settings keep the established default. */
export function ptcSettingEnabled(settingsData: string | undefined): boolean {
    try {
        return !settingsData || JSON.parse(settingsData)?.advanced?.programmaticToolCalling !== false;
    } catch {
        return true;
    }
}
