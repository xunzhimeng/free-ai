<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <!-- HTML mode - SECURITY: homeContent is admin-only setting, XSS risk is acceptable -->
    <div v-else v-html="homeContent"></div>
  </div>

  <!-- Compact Home Page -->
  <div
    v-else-if="compactHomeEnabled"
    data-testid="compact-home"
    class="flex min-h-screen flex-col bg-gray-50 text-gray-900 dark:bg-dark-950 dark:text-white"
  >
    <header class="border-b border-gray-200 px-4 py-4 sm:px-6 dark:border-dark-800">
      <nav class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 sm:gap-4">
        <div class="flex min-w-0 flex-1 items-center gap-3">
          <img
            :src="siteLogo || '/logo.svg'"
            alt="Logo"
            class="h-9 w-9 shrink-0 rounded-lg object-contain"
          />
          <span class="min-w-0 truncate text-base font-semibold">{{ siteName }}</span>
        </div>
        <div class="flex max-w-full shrink-0 flex-wrap items-center justify-end gap-2">
          <LocaleSwitcher />
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </a>
          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="flex h-10 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-gray-500 hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="md" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <button
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
            @click="toggleTheme"
          >
            <Icon v-if="isDark" name="sun" size="md" />
            <Icon v-else name="moon" size="md" />
          </button>
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="inline-flex min-h-10 shrink-0 items-center justify-center rounded-lg bg-gray-900 px-4 py-2 text-sm font-medium text-white hover:bg-gray-800 dark:bg-white dark:text-gray-900 dark:hover:bg-gray-200"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <main class="flex min-w-0 flex-1 items-center justify-center px-4 py-16 sm:px-6">
      <div class="min-w-0 max-w-2xl text-center">
        <img
          :src="siteLogo || '/logo.svg'"
          alt="Logo"
          class="mx-auto mb-6 h-20 w-20 rounded-2xl object-contain"
        />
        <h1 class="[overflow-wrap:anywhere] text-3xl font-bold md:text-4xl">{{ siteName }}</h1>
        <p class="mt-4 whitespace-pre-wrap [overflow-wrap:anywhere] text-base text-gray-600 dark:text-dark-300">{{ siteSubtitle }}</p>
        <router-link
          :to="isAuthenticated ? dashboardPath : '/login'"
          class="mt-8 inline-flex min-h-10 items-center justify-center rounded-lg bg-primary-600 px-5 py-2.5 text-sm font-medium text-white hover:bg-primary-700"
        >
          {{ isAuthenticated ? t('home.goToDashboard') : t('home.login') }}
        </router-link>
      </div>
    </main>

    <footer class="min-w-0 border-t border-gray-200 px-4 py-5 text-center text-sm text-gray-500 [overflow-wrap:anywhere] sm:px-6 dark:border-dark-800 dark:text-dark-400">
      &copy; {{ currentYear }} {{ siteName }}
    </footer>
  </div>

  <!-- Default Home Page (v6 流璃 Pearl Liquid Glass) -->
  <div
    v-else
    class="v6-home relative flex min-h-screen flex-col overflow-x-clip"
  >
    <!-- Velvety Editorial Silk Aurora Backdrop (inherits global style.css mood & glass-off tokens) -->
    <div class="v6-silk-bg z-0" aria-hidden="true">
      <div class="v6-blob v6-b1"></div>
      <div class="v6-blob v6-b2"></div>
      <div class="v6-blob v6-b3"></div>
      <div class="v6-blob v6-b4"></div>
    </div>

    <!-- Floating Frosted Pearl Header -->
    <header class="sticky top-0 z-20 border-b border-[rgba(15,23,42,0.068)] bg-[rgba(255,255,255,0.64)] px-4 backdrop-blur-2xl backdrop-saturate-150 dark:border-white/10 dark:bg-[rgba(26,30,46,0.62)] sm:px-6">
      <nav class="mx-auto flex h-14 max-w-6xl items-center justify-between gap-4">
        <!-- Brand: 光翼 SVG mark (or custom siteLogo) -->
        <div class="flex min-w-0 items-center gap-2.5">
          <div
            class="flex h-9 w-9 shrink-0 items-center justify-center overflow-hidden rounded-[12px] ring-1 ring-inset ring-white/40 dark:ring-white/20"
            :class="effectiveLogo ? 'bg-white shadow-sm dark:bg-dark-900' : 'shadow-[0_8px_20px_-6px_rgba(67,56,202,0.50)]'"
            :style="effectiveLogo ? undefined : { background: 'var(--v6-brand-grad, linear-gradient(135deg, #4338CA 0%, #7C3AED 52%, #DB2777 100%))' }"
          >
            <img
              v-if="effectiveLogo"
              :src="effectiveLogo"
              alt="Logo"
              class="h-full w-full object-contain"
              @error="logoFailed = true"
            />
            <svg v-else width="20" height="20" viewBox="0 0 24 24" fill="none" aria-hidden="true">
              <path d="M4.5 18.5L13.5 5.5L17.2 7.2L8.4 20.2L4.5 18.5Z" fill="#FFFFFF" fill-opacity="0.92" />
              <path d="M9.6 19.6L17.4 8.6L20.5 10.4L13.2 20.8L9.6 19.6Z" fill="#FFFFFF" fill-opacity="0.62" />
            </svg>
          </div>
          <span class="truncate text-sm font-bold tracking-[-0.02em] text-[color:var(--v6-ink,#0F172A)] dark:text-white">{{ siteName }}</span>
        </div>

        <!-- Nav Actions -->
        <div class="flex shrink-0 items-center gap-1.5 sm:gap-2">
          <LocaleSwitcher />

          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="inline-flex h-9 w-9 items-center justify-center rounded-xl text-[color:var(--v6-ink-2,#334155)] transition-colors hover:bg-black/[0.05] hover:text-[color:var(--v6-ink,#0F172A)] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:hover:bg-white/[0.09] dark:hover:text-white"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="sm" />
          </a>

          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="inline-flex h-9 items-center gap-1.5 rounded-xl px-2.5 text-sm font-medium text-[color:var(--v6-ink-2,#334155)] transition-colors hover:bg-black/[0.05] hover:text-[color:var(--v6-ink,#0F172A)] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:hover:bg-white/[0.09] dark:hover:text-white"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="sm" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>

          <button
            @click="toggleTheme"
            class="inline-flex h-9 w-9 items-center justify-center rounded-xl text-[color:var(--v6-ink-2,#334155)] transition-colors hover:bg-black/[0.05] hover:text-[color:var(--v6-ink,#0F172A)] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:hover:bg-white/[0.09] dark:hover:text-white"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
          >
            <Icon v-if="isDark" name="sun" size="sm" />
            <Icon v-else name="moon" size="sm" />
          </button>

          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="btn-primary inline-flex h-9 items-center rounded-xl px-3.5 text-xs font-semibold sm:text-sm"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <!-- Main Content -->
    <main class="relative z-10 flex-1 px-4 py-8 sm:px-6 sm:py-12 lg:py-14">
      <div class="mx-auto max-w-6xl space-y-6 lg:space-y-8">
        <!-- Hero Pearl Glass Card with Sculptural 光翼 SVG -->
        <section class="v6-pearl-card rounded-[24px] p-6 sm:p-10 lg:p-12">
          <div class="relative z-10 grid grid-cols-1 items-center gap-8 lg:grid-cols-12">
            <!-- Left: Editorial Headline & Glossy Obsidian / Frosted CTAs -->
            <div class="min-w-0 space-y-5 text-center lg:col-span-7 lg:text-left">
              <div class="inline-flex items-center gap-2 rounded-full border border-[rgba(15,23,42,0.09)] bg-white/75 px-3 py-1 text-xs font-medium text-[color:var(--v6-ink-2,#334155)] shadow-[inset_0_1px_0_rgba(255,255,255,0.96)] dark:border-white/15 dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
                <span class="h-[7px] w-[7px] rounded-full bg-indigo-600 dark:bg-indigo-300" aria-hidden="true"></span>
                <span>{{ t('home.dualBadge') }}</span>
              </div>

              <h1 class="text-[34px] font-bold leading-[1.1] tracking-[-0.03em] text-[color:var(--v6-ink,#0F172A)] dark:text-white sm:text-[48px]">
                <span class="v6-grad-text">{{ siteName }}</span>
              </h1>

              <p class="mx-auto max-w-xl text-[15px] leading-relaxed text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-2,#E2E8F4)] sm:text-[16px] lg:mx-0">
                {{ t('home.providers.description') }}
              </p>

              <p
                v-if="siteSubtitle"
                class="mx-auto inline-flex max-w-xl items-center gap-1.5 text-xs font-medium text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)] lg:mx-0"
              >
                <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-[#047857] dark:bg-[#4ADE80]" aria-hidden="true"></span>
                <span class="truncate">{{ siteSubtitle }}</span>
              </p>

              <!-- Primary Obsidian CTA & Frosted Secondary CTAs -->
              <div class="flex flex-wrap items-center justify-center gap-3 pt-1 lg:justify-start">
                <router-link
                  :to="isAuthenticated ? dashboardPath : '/login'"
                  class="btn btn-primary rounded-xl px-6 py-2.5 text-sm font-semibold"
                >
                  {{ isAuthenticated ? t('home.goToDashboard') : t('home.getStarted') }}
                  <Icon name="arrowRight" size="sm" class="ml-1.5" :stroke-width="2" />
                </router-link>

                <router-link
                  v-if="showModelPlazaEntry"
                  to="/model-plaza"
                  class="v6-btn-soft inline-flex items-center gap-1.5 px-5 py-2.5 text-sm font-medium"
                >
                  <Icon name="grid" size="sm" class="text-[color:var(--v6-brand,#3730A3)] dark:text-[color:var(--v6-price-col,#C7D2FE)]" />
                  {{ t('home.heroModelPlazaCta') }}
                </router-link>

                <router-link
                  v-if="showModelPlazaEntry"
                  to="/model-plaza?tab=video"
                  data-testid="home-video-plaza-link"
                  class="v6-btn-soft inline-flex items-center gap-1.5 px-5 py-2.5 text-sm font-medium"
                >
                  <Icon name="play" size="sm" class="text-[color:var(--v6-dur-fg,#0369A1)] dark:text-[color:var(--v6-dur-fg,#7DD3FC)]" />
                  {{ t('home.heroVideoCta') }}
                </router-link>
              </div>

              <!-- Live Stats (reserved height prevents layout jump) -->
              <div class="flex min-h-[28px] flex-wrap items-center justify-center gap-x-5 gap-y-2 pt-1 lg:justify-start">
                <div
                  v-if="liveLlmGroupCount > 0 || liveVideoModelCount > 0"
                  class="flex flex-wrap items-center gap-x-5 gap-y-1.5 text-xs font-medium tabular-nums text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]"
                  data-testid="home-live-stats"
                >
                  <span v-if="liveLlmGroupCount > 0" class="inline-flex items-center gap-1.5">
                    <span class="h-[6px] w-[6px] rounded-full bg-indigo-500" aria-hidden="true"></span>
                    {{ t('home.liveStats.llmGroups', { count: liveLlmGroupCount }) }}
                  </span>
                  <span v-if="liveVideoModelCount > 0" class="inline-flex items-center gap-1.5">
                    <span class="h-[6px] w-[6px] rounded-full bg-sky-500" aria-hidden="true"></span>
                    {{ t('home.liveStats.videoModels', { count: liveVideoModelCount }) }}
                  </span>
                </div>
                <div
                  v-else-if="plazaLoading"
                  class="flex flex-wrap items-center gap-2.5"
                  data-testid="home-live-stats-skeleton"
                  aria-hidden="true"
                >
                  <span class="h-[22px] w-24 animate-pulse rounded-full bg-black/[0.06] dark:bg-white/[0.08]"></span>
                  <span class="h-[22px] w-28 animate-pulse rounded-full bg-black/[0.06] dark:bg-white/[0.08]"></span>
                </div>
              </div>
            </div>

            <!-- Right: Original Iridescent Pearl Wing Sculpture (光翼) -->
            <div class="relative flex min-h-[250px] items-center justify-center lg:col-span-5">
              <svg class="v6-wing-bob w-full max-w-[350px]" viewBox="0 0 380 280" fill="none" aria-hidden="true">
                <defs>
                  <linearGradient id="v6OpalW1" x1="50" y1="240" x2="290" y2="30" gradientUnits="userSpaceOnUse">
                    <stop stop-color="#4F46E5" stop-opacity="0.72" />
                    <stop offset="0.52" stop-color="#EC4899" stop-opacity="0.58" />
                    <stop offset="1" stop-color="#FFFFFF" stop-opacity="0.92" />
                  </linearGradient>
                  <linearGradient id="v6OpalW2" x1="120" y1="250" x2="340" y2="60" gradientUnits="userSpaceOnUse">
                    <stop stop-color="#38BDF8" stop-opacity="0.72" />
                    <stop offset="1" stop-color="#EC4899" stop-opacity="0.78" />
                  </linearGradient>
                </defs>
                <circle cx="192" cy="142" r="106" fill="rgba(255,255,255,0.22)" stroke="rgba(255,255,255,0.72)" stroke-width="1.2" />
                <path d="M58 212 L176 46 L246 68 L128 232 Z" fill="url(#v6OpalW1)" stroke="rgba(255,255,255,0.92)" stroke-width="1.4" />
                <line x1="114" y1="184" x2="164" y2="178" stroke="#FFFFFF" stroke-width="3" stroke-linecap="round" />
                <line x1="130" y1="160" x2="186" y2="152" stroke="#FFFFFF" stroke-width="3" stroke-linecap="round" stroke-opacity="0.75" />
                <path d="M138 228 L252 68 L322 98 L208 250 Z" fill="url(#v6OpalW2)" stroke="rgba(255,255,255,0.95)" stroke-width="1.5" />
                <rect x="206" y="132" width="66" height="44" rx="12" fill="rgba(15,18,28,0.62)" stroke="rgba(255,255,255,0.82)" stroke-width="1.2" />
                <path d="M233 145 L251 154 L233 163 Z" fill="#FFFFFF" />
                <circle cx="294" cy="74" r="6" fill="#FFFFFF" />
              </svg>

              <!-- Floating Frosted Telemetry Cards -->
              <div class="v6-pearl-card absolute left-0 top-2 rounded-[14px] px-3.5 py-2 text-xs sm:-left-1">
                <div class="text-[11px] text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">{{ t('home.protocolToggle.llm') }}</div>
                <div class="mt-0.5 text-[15px] font-bold tabular-nums text-[color:var(--v6-ink,#0F172A)] dark:text-white">
                  {{ liveLlmGroupCount > 0 ? liveLlmGroupCount : 'LLM' }}
                </div>
              </div>
              <div class="v6-pearl-card absolute bottom-2 right-0 rounded-[14px] px-3.5 py-2 text-xs">
                <div class="text-[11px] text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">{{ t('home.protocolToggle.video') }}</div>
                <div class="mt-0.5 text-[15px] font-bold tabular-nums text-[color:var(--v6-ink,#0F172A)] dark:text-white">
                  {{ liveVideoModelCount > 0 ? liveVideoModelCount : 'Video' }}
                </div>
              </div>
            </div>
          </div>
        </section>

        <!-- Equal-Rank Twin Flagship Glass Portals (LLM & Video) -->
        <section class="grid grid-cols-1 gap-4 md:grid-cols-2">
          <!-- LLM Portal -->
          <div class="v6-pearl-card v6-card-hover flex flex-col justify-between gap-4 rounded-[20px] p-6">
            <div class="space-y-3">
              <div class="flex items-center justify-between gap-2">
                <span class="rounded-lg bg-[rgba(15,23,42,0.048)] px-2.5 py-0.5 text-xs font-semibold text-[color:var(--v6-ink-2,#334155)] ring-1 ring-inset ring-[rgba(15,23,42,0.075)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)] dark:ring-white/15">
                  {{ t('home.ecosystem.llmHeading') }}
                </span>
                <span v-if="liveLlmGroupCount > 0" class="text-xs font-semibold tabular-nums text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
                  {{ t('home.liveStats.llmGroups', { count: liveLlmGroupCount }) }}
                </span>
              </div>
              <h2 class="text-[19px] font-bold tracking-[-0.02em] text-[color:var(--v6-ink,#0F172A)] dark:text-white">
                {{ t('home.capabilities.llmTitle') }}
              </h2>
              <p class="text-[13px] leading-relaxed text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
                {{ t('home.capabilities.llmDesc') }}
              </p>
              <div class="grid grid-cols-2 gap-2 pt-1">
                <div
                  v-for="item in llmEcosystem"
                  :key="item.name"
                  class="inline-flex items-center gap-2 rounded-xl border border-[rgba(15,23,42,0.075)] bg-white/65 px-3 py-2 dark:border-white/10 dark:bg-white/[0.06]"
                >
                  <span class="flex h-6 w-6 shrink-0 items-center justify-center rounded-lg bg-[rgba(67,56,202,0.11)] text-[11px] font-bold text-[color:var(--v6-brand,#3730A3)] dark:bg-indigo-400/20 dark:text-indigo-200">
                    {{ item.badge }}
                  </span>
                  <span class="truncate text-xs font-semibold text-[color:var(--v6-ink,#0F172A)] dark:text-white">{{ item.name }}</span>
                </div>
              </div>
            </div>

            <div v-if="showModelPlazaEntry" class="border-t border-[rgba(15,23,42,0.06)] pt-3 dark:border-white/[0.08]">
              <router-link
                to="/model-plaza?tab=llm"
                data-testid="home-llm-plaza-link"
                class="inline-flex items-center gap-1 text-sm font-semibold text-[color:var(--v6-brand,#3730A3)] transition hover:opacity-80 dark:text-white"
              >
                {{ t('home.ecosystem.llmBrowse') }}
                <Icon name="arrowRight" size="xs" />
              </router-link>
            </div>
          </div>

          <!-- Video Portal -->
          <div class="v6-pearl-card v6-card-hover flex flex-col justify-between gap-4 rounded-[20px] p-6">
            <div class="space-y-3">
              <div class="flex items-center justify-between gap-2">
                <span class="rounded-lg bg-[var(--v6-dur-bg,rgba(14,165,233,0.11))] px-2.5 py-0.5 text-xs font-semibold text-[color:var(--v6-dur-fg,#0369A1)] dark:text-[color:var(--v6-dur-fg,#7DD3FC)]">
                  {{ t('home.ecosystem.videoHeading') }}
                </span>
                <span v-if="liveVideoModelCount > 0" class="text-xs font-semibold tabular-nums text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
                  {{ t('home.liveStats.videoModels', { count: liveVideoModelCount }) }}
                </span>
              </div>
              <h2 class="text-[19px] font-bold tracking-[-0.02em] text-[color:var(--v6-ink,#0F172A)] dark:text-white">
                {{ t('home.capabilities.videoTitle') }}
              </h2>
              <p class="text-[13px] leading-relaxed text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
                {{ t('home.capabilities.videoDesc') }}
              </p>
              <div class="flex flex-wrap gap-2 pt-1">
                <div
                  v-for="item in displayedVideoChips"
                  :key="item.name"
                  class="inline-flex items-center gap-1.5 rounded-xl border border-[rgba(15,23,42,0.075)] bg-white/65 px-3 py-1.5 dark:border-white/10 dark:bg-white/[0.06]"
                >
                  <span class="text-xs font-semibold text-[color:var(--v6-ink,#0F172A)] dark:text-white">{{ item.name }}</span>
                  <span
                    v-if="item.count !== null"
                    class="text-[11px] font-semibold tabular-nums text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]"
                  >
                    {{ item.count }}
                  </span>
                  <span
                    v-else
                    class="text-[10px] font-medium text-[color:var(--v6-dur-fg,#0369A1)] dark:text-[color:var(--v6-dur-fg,#7DD3FC)]"
                  >
                    {{ t('home.ecosystem.videoAvailable') }}
                  </span>
                </div>
              </div>
            </div>

            <div v-if="showModelPlazaEntry" class="border-t border-[rgba(15,23,42,0.06)] pt-3 dark:border-white/[0.08]">
              <router-link
                to="/model-plaza?tab=video"
                class="inline-flex items-center gap-1 text-sm font-semibold text-[color:var(--v6-brand,#3730A3)] transition hover:opacity-80 dark:text-white"
              >
                {{ t('home.ecosystem.videoBrowse') }}
                <Icon name="arrowRight" size="xs" />
              </router-link>
            </div>
          </div>
        </section>

        <!-- Dual-Protocol Code Preview Below Fold -->
        <section
          class="v6-pearl-card protocol-card space-y-3 rounded-[20px] p-5"
          data-testid="hero-protocol-card"
        >
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 class="text-[15px] font-semibold text-[color:var(--v6-ink,#0F172A)] dark:text-white">
                {{ t('home.providers.title') }}
              </h2>
              <p class="text-xs text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
                {{ heroProtocol === 'llm' ? t('home.protocolToggle.llmComment') : t('home.protocolToggle.videoComment') }}
              </p>
            </div>

            <div
              class="v6-seg-track"
              role="tablist"
            >
              <button
                type="button"
                role="tab"
                data-testid="hero-protocol-llm"
                :aria-selected="heroProtocol === 'llm'"
                class="v6-seg-btn"
                :class="{ 'is-active': heroProtocol === 'llm' }"
                @click="heroProtocol = 'llm'"
              >
                {{ t('home.protocolToggle.llm') }}
              </button>
              <button
                type="button"
                role="tab"
                data-testid="hero-protocol-video"
                :aria-selected="heroProtocol === 'video'"
                class="v6-seg-btn"
                :class="{ 'is-active': heroProtocol === 'video' }"
                @click="heroProtocol = 'video'"
              >
                {{ t('home.protocolToggle.video') }}
              </button>
            </div>
          </div>

          <div class="rounded-[14px] bg-[#141722] p-4 font-mono text-xs leading-relaxed text-[#E8ECF5] sm:p-5">
            <template v-if="heroProtocol === 'llm'">
              <div class="mb-2 flex items-center justify-between gap-2 text-[11px]">
                <span class="text-slate-400">{{ t('home.protocolToggle.llmComment') }}</span>
                <span class="rounded-md bg-emerald-500/15 px-2 py-0.5 font-semibold text-emerald-300">
                  {{ t('home.protocolToggle.llmStatus') }}
                </span>
              </div>
              <pre class="overflow-x-auto"><code><span class="text-sky-400">POST</span> <span class="text-teal-300">/v1/messages</span>
<span class="text-slate-400">Authorization:</span> Bearer $API_KEY

{
  <span class="text-purple-300">"model"</span>: <span class="text-amber-300">"claude-sonnet-4"</span>,
  <span class="text-purple-300">"max_tokens"</span>: <span class="text-emerald-300">1024</span>,
  <span class="text-purple-300">"messages"</span>: [{ <span class="text-purple-300">"role"</span>: <span class="text-amber-300">"user"</span>, <span class="text-purple-300">"content"</span>: <span class="text-amber-300">"Hello!"</span> }]
}</code></pre>
              <div class="mt-3 border-t border-white/10 pt-3 text-[11px] text-emerald-300">
                { "type": "message", "usage": { "input_tokens": 12, "output_tokens": 18 } }
              </div>
            </template>
            <template v-else>
              <div class="mb-2 flex items-center justify-between gap-2 text-[11px]">
                <span class="text-slate-400">{{ t('home.protocolToggle.videoComment') }}</span>
                <span class="rounded-md bg-sky-500/15 px-2 py-0.5 font-semibold text-sky-300">
                  {{ t('home.protocolToggle.videoStatus') }}
                </span>
              </div>
              <pre class="overflow-x-auto"><code><span class="text-sky-400">POST</span> <span class="text-teal-300">/v1/videos</span>
<span class="text-slate-400">Idempotency-Key:</span> 8f3b-4c2a-91d0

{
  <span class="text-purple-300">"model"</span>: <span class="text-amber-300">"{{ heroVideoPreview.model }}"</span>,
  <span class="text-purple-300">"mode"</span>: <span class="text-amber-300">"{{ heroVideoPreview.mode }}"</span>,
  <span class="text-purple-300">"resolution"</span>: <span class="text-amber-300">"{{ heroVideoPreview.resolution }}"</span>,
  <span class="text-purple-300">"seconds"</span>: <span class="text-emerald-300">{{ heroVideoPreview.seconds }}</span>
}</code></pre>
              <div class="mt-3 border-t border-white/10 pt-3 text-[11px] text-sky-300">
                { "task_id": "video_…", "status": "queued", "endpoint": "/v1/videos" }
              </div>
            </template>
          </div>
        </section>

        <!-- 4-Card Capabilities Strip -->
        <section class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4" data-testid="home-capabilities">
          <div class="v6-pearl-card v6-card-hover rounded-[20px] p-5">
            <div class="mb-3 flex h-9 w-9 items-center justify-center rounded-xl bg-[rgba(67,56,202,0.10)] text-[color:var(--v6-brand,#3730A3)] dark:bg-indigo-400/15 dark:text-indigo-200">
              <Icon name="server" size="md" />
            </div>
            <h3 class="text-sm font-semibold text-[color:var(--v6-ink,#0F172A)] dark:text-white">
              {{ t('home.capabilities.llmTitle') }}
            </h3>
            <p class="mt-1.5 text-xs leading-relaxed text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
              {{ t('home.capabilities.llmDesc') }}
            </p>
          </div>

          <div class="v6-pearl-card v6-card-hover rounded-[20px] p-5">
            <div class="mb-3 flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--v6-dur-bg,rgba(14,165,233,0.11))] text-[color:var(--v6-dur-fg,#0369A1)] dark:text-[color:var(--v6-dur-fg,#7DD3FC)]">
              <Icon name="play" size="md" />
            </div>
            <h3 class="text-sm font-semibold text-[color:var(--v6-ink,#0F172A)] dark:text-white">
              {{ t('home.capabilities.videoTitle') }}
            </h3>
            <p class="mt-1.5 text-xs leading-relaxed text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
              {{ t('home.capabilities.videoDesc') }}
            </p>
          </div>

          <div class="v6-pearl-card v6-card-hover rounded-[20px] p-5">
            <div class="mb-3 flex h-9 w-9 items-center justify-center rounded-xl bg-[rgba(15,23,42,0.055)] text-[color:var(--v6-ink-2,#334155)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
              <Icon name="shield" size="md" />
            </div>
            <h3 class="text-sm font-semibold text-[color:var(--v6-ink,#0F172A)] dark:text-white">
              {{ t('home.capabilities.failoverTitle') }}
            </h3>
            <p class="mt-1.5 text-xs leading-relaxed text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
              {{ t('home.capabilities.failoverDesc') }}
            </p>
          </div>

          <div class="v6-pearl-card v6-card-hover rounded-[20px] p-5">
            <div class="mb-3 flex h-9 w-9 items-center justify-center rounded-xl bg-[rgba(15,23,42,0.055)] text-[color:var(--v6-ink-2,#334155)] dark:bg-white/[0.08] dark:text-[color:var(--v6-ink-2,#E2E8F4)]">
              <Icon name="chart" size="md" />
            </div>
            <h3 class="text-sm font-semibold text-[color:var(--v6-ink,#0F172A)] dark:text-white">
              {{ t('home.capabilities.billingTitle') }}
            </h3>
            <p class="mt-1.5 text-xs leading-relaxed text-[color:var(--v6-ink-2,#334155)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
              {{ t('home.capabilities.billingDesc') }}
            </p>
          </div>
        </section>
      </div>
    </main>

    <!-- Footer -->
    <footer class="relative z-10 border-t border-[rgba(15,23,42,0.068)] px-6 py-7 dark:border-white/10">
      <div
        class="mx-auto flex max-w-6xl flex-col items-center justify-center gap-4 text-center sm:flex-row sm:text-left"
      >
        <p class="text-sm text-[color:var(--v6-ink-3,#5B687E)] dark:text-[color:var(--v6-ink-3,#A8B6CC)]">
          &copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}
        </p>
        <div class="flex items-center gap-4">
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="text-sm text-[color:var(--v6-ink-3,#5B687E)] transition-colors hover:text-[color:var(--v6-ink,#0F172A)] dark:text-[color:var(--v6-ink-3,#A8B6CC)] dark:hover:text-white"
          >
            {{ t('home.docs') }}
          </a>
          <a
            :href="githubUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="text-sm text-[color:var(--v6-ink-3,#5B687E)] transition-colors hover:text-[color:var(--v6-ink,#0F172A)] dark:text-[color:var(--v6-ink-3,#A8B6CC)] dark:hover:text-white"
          >
            GitHub
          </a>
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { getModelPlaza, type ModelPlazaResponse } from '@/api/modelPlaza'

const { t } = useI18n()

const authStore = useAuthStore()
const appStore = useAppStore()

// Site settings - directly from appStore (already initialized from injected config)
const siteName = computed(() => appStore.cachedPublicSettings?.site_name || appStore.siteName || 'Sub2API')
const siteLogo = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const logoFailed = ref(false)
const effectiveLogo = computed(() => (!logoFailed.value && siteLogo.value ? siteLogo.value : ''))
watch(siteLogo, () => { logoFailed.value = false })
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || 'AI API Gateway Platform')
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))

// Check if homeContent is a URL (for iframe display)
const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

// Theme
const isDark = ref(document.documentElement.classList.contains('dark'))
const heroProtocol = ref<'llm' | 'video'>('llm')
const livePlaza = ref<ModelPlazaResponse | null>(null)
const plazaLoading = ref(false)
let plazaController: AbortController | undefined
let isUnmounted = false

// GitHub URL
const githubUrl = 'https://github.com/Wei-Shaw/sub2api'

// Auth state
const isAuthenticated = computed(() => authStore.isAuthenticated)
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true,
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value),
)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => isAdmin.value ? '/admin/dashboard' : '/dashboard')

const llmEcosystem = computed(() => [
  { name: t('home.providers.claude'), badge: 'C' },
  { name: 'GPT', badge: 'G' },
  { name: t('home.providers.gemini'), badge: 'G' },
  { name: t('home.providers.antigravity'), badge: 'A' }
])

const liveLlmGroupCount = computed(() => livePlaza.value?.groups?.length ?? 0)
const liveVideoModels = computed(() => livePlaza.value?.video_catalog?.models ?? [])
const liveVideoModelCount = computed(() => liveVideoModels.value.length)

const heroVideoPreview = computed(() => {
  const first = liveVideoModels.value[0]
  return {
    model: first?.id || '<video-model-id>',
    mode: first?.capabilities?.[0] || 'text-to-video',
    resolution: first?.resolutions?.[0] || '720p',
    seconds: 5
  }
})

// Dynamically derive families from live video_catalog; when unavailable/auth-gated, show generic capabilities only.
const displayedVideoChips = computed<Array<{ name: string; count: number | null }>>(() => {
  if (liveVideoModels.value.length === 0) {
    return [
      t('home.ecosystem.capText'),
      t('home.ecosystem.capImage'),
      t('home.ecosystem.capFrames'),
      t('home.ecosystem.capReference')
    ].map((name) => ({ name, count: null }))
  }
  const counts = new Map<string, number>()
  for (const model of liveVideoModels.value) {
    const key = model.family || 'Other'
    counts.set(key, (counts.get(key) ?? 0) + 1)
  }
  return [...counts.entries()]
    .map(([name, count]) => ({ name, count }))
    .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name))
    .slice(0, 8)
})

// Current year for footer
const currentYear = computed(() => new Date().getFullYear())

// Toggle theme
function toggleTheme() {
  isDark.value = !isDark.value
  document.documentElement.classList.toggle('dark', isDark.value)
  localStorage.setItem('theme', isDark.value ? 'dark' : 'light')
}

// Initialize theme
function initTheme() {
  const savedTheme = localStorage.getItem('theme')
  if (
    savedTheme === 'dark' ||
    (!savedTheme && window.matchMedia('(prefers-color-scheme: dark)').matches)
  ) {
    isDark.value = true
    document.documentElement.classList.add('dark')
  }
}

async function loadPublicPlazaPreview() {
  if (hasHomeContent.value || compactHomeEnabled.value || !showModelPlazaEntry.value) {
    plazaLoading.value = false
    return
  }
  plazaController?.abort()
  const controller = new AbortController()
  plazaController = controller
  plazaLoading.value = true
  try {
    livePlaza.value = await getModelPlaza({ signal: controller.signal })
  } catch {
    if (plazaController !== controller) return
    // Fail-soft on public landing page: keep static ecosystem chips with zero fabricated prices.
    livePlaza.value = null
  } finally {
    if (plazaController === controller && !isUnmounted) {
      plazaLoading.value = false
    }
  }
}

onMounted(async () => {
  initTheme()
  authStore.checkAuth()

  if (!appStore.publicSettingsLoaded) {
    await appStore.fetchPublicSettings()
  }

  if (!isUnmounted) {
    void loadPublicPlazaPreview()
  }
})

onUnmounted(() => {
  isUnmounted = true
  plazaController?.abort()
})
</script>

<style scoped>
.v6-home {
  background: var(--v6-canvas, #eef0f6);
  color: var(--v6-ink, #0f172a);
}

.v6-pearl-card {
  position: relative;
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(255, 255, 255, 0.88) 0%, rgba(255, 255, 255, 0.68) 58%, rgba(255, 255, 255, 0.80) 100%));
  backdrop-filter: blur(28px) saturate(200%);
  -webkit-backdrop-filter: blur(28px) saturate(200%);
  box-shadow:
    inset 0 1px 0.5px rgba(255, 255, 255, 0.96),
    inset 1px 0 0 rgba(255, 255, 255, 0.38),
    0 0 0 1px rgba(15, 23, 42, 0.068),
    0 14px 34px -16px rgba(32, 28, 76, 0.16),
    0 2px 6px -1px rgba(15, 23, 42, 0.045);
  transition: transform 0.24s cubic-bezier(0.22, 1, 0.36, 1), box-shadow 0.24s ease;
}

.v6-card-hover:hover {
  transform: translateY(-2px);
  box-shadow:
    inset 0 1px 0.5px rgba(255, 255, 255, 0.98),
    0 0 0 1px rgba(99, 102, 241, 0.20),
    0 22px 44px -16px rgba(99, 102, 241, 0.22),
    0 4px 12px -2px rgba(15, 23, 42, 0.06);
}

.v6-grad-text {
  background: var(--v6-brand-grad, linear-gradient(135deg, #4338ca 0%, #7c3aed 52%, #db2777 100%));
  -webkit-background-clip: text;
  background-clip: text;
  color: transparent;
}

.v6-btn-soft {
  background: rgba(255, 255, 255, 0.74);
  backdrop-filter: blur(16px);
  border: 1px solid rgba(15, 23, 42, 0.10);
  color: var(--v6-ink, #0f172a);
  border-radius: 12px;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.96);
  transition: all 0.16s ease;
}

.v6-btn-soft:hover {
  background: rgba(255, 255, 255, 0.96);
  border-color: rgba(67, 56, 202, 0.34);
}

.v6-seg-track {
  display: inline-flex;
  align-items: center;
  padding: 3px;
  border-radius: 13px;
  background: rgba(15, 23, 42, 0.048);
  border: 1px solid rgba(15, 23, 42, 0.075);
}

.v6-seg-btn {
  padding: 5px 12px;
  border-radius: 10px;
  font-size: 12px;
  font-weight: 500;
  color: var(--v6-ink-2, #334155);
  white-space: nowrap;
  transition: all 0.16s ease;
}

.v6-seg-btn.is-active {
  background: rgba(255, 255, 255, 0.94);
  color: var(--v6-ink, #0f172a);
  font-weight: 600;
  box-shadow: 0 6px 18px -6px rgba(30, 27, 75, 0.16), 0 1px 2px rgba(15, 23, 42, 0.05);
}

.v6-wing-bob {
  animation: v6WingBob 7s ease-in-out infinite alternate;
}

@keyframes v6WingBob {
  from { transform: translateY(0px) rotate(-0.8deg); }
  to { transform: translateY(-9px) rotate(1.1deg); }
}

.protocol-card {
  transition: transform 0.25s ease, box-shadow 0.25s ease;
}

@media (prefers-reduced-motion: reduce) {
  .v6-wing-bob,
  .v6-pearl-card,
  .v6-card-hover:hover,
  .protocol-card {
    animation: none;
    transition: none;
    transform: none;
  }
}
</style>

<style>
.dark .v6-home {
  background: var(--v6-canvas, #161824);
  color: #ffffff;
}

.dark .v6-home .v6-pearl-card {
  background: var(--v6-card-bg, linear-gradient(150deg, rgba(255, 255, 255, 0.115) 0%, rgba(255, 255, 255, 0.065) 58%, rgba(255, 255, 255, 0.085) 100%));
  box-shadow:
    inset 0 1px 0.5px rgba(255, 255, 255, 0.22),
    0 0 0 1px rgba(255, 255, 255, 0.08),
    0 18px 42px -18px rgba(0, 0, 0, 0.56);
}

.dark .v6-home .v6-card-hover:hover {
  box-shadow:
    inset 0 1px 0.5px rgba(255, 255, 255, 0.28),
    0 0 0 1px rgba(255, 255, 255, 0.18),
    0 24px 52px -16px rgba(0, 0, 0, 0.68);
}

.dark .v6-home .v6-btn-soft {
  background: rgba(255, 255, 255, 0.085);
  border-color: rgba(255, 255, 255, 0.15);
  color: #ffffff;
  box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.22);
}

.dark .v6-home .v6-btn-soft:hover {
  background: rgba(255, 255, 255, 0.14);
}

.dark .v6-home .v6-seg-track {
  background: rgba(255, 255, 255, 0.085);
  border-color: rgba(255, 255, 255, 0.13);
}

.dark .v6-home .v6-seg-btn {
  color: #e2e8f4;
}

.dark .v6-home .v6-seg-btn.is-active {
  background: rgba(255, 255, 255, 0.16);
  color: #ffffff;
  box-shadow: 0 8px 20px -8px rgba(0, 0, 0, 0.45), inset 0 1px 0 rgba(255, 255, 255, 0.28);
}
</style>
