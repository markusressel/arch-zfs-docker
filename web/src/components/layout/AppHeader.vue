<script setup lang="ts">
import {
  mdiBookOpenPageVariantOutline,
  mdiFolderOutline,
  mdiGithub,
  mdiThemeLightDark,
  mdiWeatherNight,
  mdiWeatherSunny,
} from "@mdi/js";
import { computed } from "vue";
import { useSettings } from "../../composables/useSettings";
import { useThemeChoice } from "../../composables/useThemeChoice";
import AppButton from "../ui/AppButton.vue";

const { settings } = useSettings();
const { choice, choices } = useThemeChoice();

// The demo build (GitHub Pages) has no server: no file index, and a chip that says what it is. The screenshots
// are taken from the demo with ?screenshot, which shows the header of a real instance.
const demo =
  import.meta.env.MODE === "demo" &&
  !new URLSearchParams(window.location.search).has("screenshot");

// Plain file index of the pacman repository, served by the Go server outside of the web app.
// The icon of the project, from web/public, under the base path of the build (/ui/ or relative in the demo).
const iconUrl = `${import.meta.env.BASE_URL}icon.svg`;
const filesUrl = computed(
  () => `/${settings.value?.repoName || "zfslocal"}/x86_64/`,
);

// The project and its documentation (zensical.toml: repo_url, site_url).
const REPO_URL = "https://github.com/markusressel/arch-zfs-builder";
const DOCS_URL = "https://markusressel.github.io/arch-zfs-builder/";

const THEME_ICONS = {
  system: mdiThemeLightDark,
  light: mdiWeatherSunny,
  dark: mdiWeatherNight,
};
const THEME_LABELS = {
  system: "System theme",
  light: "Light theme",
  dark: "Dark theme",
};
function nextTheme() {
  choice.value = choices[(choices.indexOf(choice.value) + 1) % choices.length]!;
}
</script>

<template>
  <v-app-bar flat border="b" color="surface" density="comfortable">
    <div class="app-bar-content d-flex align-center ga-3 px-4">
      <RouterLink
        :to="{ name: 'dashboard' }"
        class="brand d-flex align-center ga-3"
        title="Back to the dashboard"
      >
        <img :src="iconUrl" class="logo" width="32" height="32" alt="" />
        <h1 class="text-title-large font-weight-bold">
          Arch Linux ZFS Repository
        </h1>
      </RouterLink>
      <v-spacer />
      <v-chip
        v-if="demo"
        color="warning"
        href="https://github.com/markusressel/arch-zfs-builder"
        target="_blank"
        rel="noopener"
      >
        Demo with made-up data
      </v-chip>
      <v-chip color="success" class="d-none d-sm-flex"
        >{{ settings?.repoName || "zfslocal" }} • x86_64</v-chip
      >
      <AppButton v-if="!demo" size="small" :href="filesUrl"
        ><v-icon :icon="mdiFolderOutline" start />Browse files</AppButton
      >
      <div class="d-flex align-center">
        <v-btn
          :icon="mdiBookOpenPageVariantOutline"
          :href="DOCS_URL"
          target="_blank"
          rel="noopener"
          title="Documentation"
          aria-label="Documentation"
          variant="text"
          size="small"
        />
        <v-btn
          :icon="mdiGithub"
          :href="REPO_URL"
          target="_blank"
          rel="noopener"
          title="Source code on GitHub"
          aria-label="Source code on GitHub"
          variant="text"
          size="small"
        />
        <v-btn
          :icon="THEME_ICONS[choice]"
          :title="`${THEME_LABELS[choice]} (click to switch)`"
          :aria-label="`${THEME_LABELS[choice]} (click to switch)`"
          variant="text"
          size="small"
          @click="nextTheme"
        />
      </div>
    </div>
  </v-app-bar>
</template>

<style scoped>
.app-bar-content {
  width: 100%;
  max-width: 1200px;
  margin: 0 auto;
}

.brand {
  color: inherit;
  text-decoration: none;
}

.logo {
  flex: none;
}
</style>
