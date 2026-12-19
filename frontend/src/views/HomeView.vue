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

  <!-- Default Home Page -->
  <div
    v-else
    class="relative flex min-h-screen flex-col overflow-x-clip bg-[#f2f5fb] dark:bg-[#070b14]"
  >
    <!-- Unified 3-Orb Static Aurora Backdrop -->
    <div class="pointer-events-none fixed inset-0 bg-mesh-gradient" aria-hidden="true"></div>
    <div
      class="pointer-events-none fixed inset-0 bg-[linear-gradient(rgba(15,23,42,0.025)_1px,transparent_1px),linear-gradient(90deg,rgba(15,23,42,0.025)_1px,transparent_1px)] bg-[size:56px_56px] [mask-image:radial-gradient(ellipse_at_top,black_25%,transparent_72%)] dark:bg-[linear-gradient(rgba(255,255,255,0.03)_1px,transparent_1px),linear-gradient(90deg,rgba(255,255,255,0.03)_1px,transparent_1px)]"
      aria-hidden="true"
    ></div>

    <!-- Frosted Glass Header -->
    <header class="glass sticky top-0 z-20 border-b px-4 sm:px-6">
      <nav class="mx-auto flex h-14 max-w-6xl items-center justify-between gap-4">
        <!-- Logo + Brand (monogram fallback eliminates blank flash while loading) -->
        <div class="flex min-w-0 items-center gap-2.5">
          <div
            class="flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden rounded-xl bg-gradient-to-br from-primary-600 to-primary-700 text-xs font-bold text-white shadow-sm ring-1 ring-inset ring-white/20"
          >
            <img
              v-if="effectiveLogo"
              :src="effectiveLogo"
              alt="Logo"
              class="h-full w-full bg-white object-contain dark:bg-dark-900"
              @error="logoFailed = true"
            />
            <span v-else aria-hidden="true">{{ brandInitial }}</span>
          </div>
          <span class="truncate text-sm font-semibold tracking-tight text-gray-900 dark:text-white">{{ siteName }}</span>
        </div>

        <!-- Nav Actions -->
        <div class="flex shrink-0 items-center gap-1.5 sm:gap-2">
          <LocaleSwitcher />

          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="inline-flex h-9 w-9 items-center justify-center rounded-xl text-gray-600 transition-colors hover:bg-gray-900/[0.05] hover:text-gray-900 dark:text-dark-300 dark:hover:bg-white/[0.08] dark:hover:text-white"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="sm" />
          </a>

          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="inline-flex h-9 items-center gap-1.5 rounded-xl px-2.5 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-900/[0.05] hover:text-gray-900 dark:text-dark-300 dark:hover:bg-white/[0.08] dark:hover:text-white"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="sm" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>

          <button
            @click="toggleTheme"
            class="inline-flex h-9 w-9 items-center justify-center rounded-xl text-gray-600 transition-colors hover:bg-gray-900/[0.05] hover:text-gray-900 dark:text-dark-300 dark:hover:bg-white/[0.08] dark:hover:text-white"
            :title="isDark ? t('home.switchToLight') : t('home.switchToDark')"
          >
            <Icon v-if="isDark" name="sun" size="sm" />
            <Icon v-else name="moon" size="sm" />
          </button>

          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="btn-primary inline-flex h-9 items-center rounded-xl px-3.5 text-xs font-semibold transition-[transform,box-shadow,filter] duration-150 sm:text-sm"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <!-- Main Content -->
    <main class="relative z-10 flex-1 px-6 py-12 lg:py-20">
      <div class="mx-auto max-w-6xl space-y-14 lg:space-y-20">
        <!-- Hero Section -->
        <section class="flex flex-col items-center justify-between gap-10 lg:flex-row lg:gap-14">
          <!-- Left: Headline & Dual CTAs -->
          <div class="min-w-0 flex-1 text-center lg:text-left">
            <span
              class="glass-card inline-flex items-center gap-2 rounded-full px-3.5 py-1 text-xs font-semibold text-primary-700 dark:text-primary-300"
            >
              <Icon name="sparkles" size="xs" />
              {{ t('home.dualBadge') }}
            </span>

            <h1
              class="mt-5 text-4xl font-bold tracking-[-0.03em] text-gray-900 dark:text-white md:text-5xl lg:text-6xl"
            >
              {{ siteName }}
            </h1>
            <p class="mx-auto mt-4 max-w-xl text-base leading-relaxed text-gray-600 dark:text-dark-300 md:text-lg lg:mx-0">
              {{ t('home.providers.description') }}
            </p>
            <p
              v-if="siteSubtitle"
              class="mx-auto mt-2.5 inline-flex max-w-xl items-center gap-1.5 rounded-full border border-gray-200/80 bg-white/55 px-3 py-1 text-xs font-medium text-gray-600 dark:border-white/10 dark:bg-white/[0.04] dark:text-dark-300 lg:mx-0"
            >
              <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-primary-500"></span>
              <span class="truncate">{{ siteSubtitle }}</span>
            </p>

            <!-- Primary & Secondary Glass Pills -->
            <div class="mt-7 flex flex-wrap items-center justify-center gap-3 lg:justify-start">
              <router-link
                :to="isAuthenticated ? dashboardPath : '/login'"
                class="btn btn-primary rounded-xl px-6 py-3 text-sm font-semibold"
              >
                {{ isAuthenticated ? t('home.goToDashboard') : t('home.getStarted') }}
                <Icon name="arrowRight" size="sm" class="ml-1.5" :stroke-width="2" />
              </router-link>

              <router-link
                v-if="showModelPlazaEntry"
                to="/model-plaza"
                class="glass-card card-hover inline-flex items-center gap-1.5 rounded-xl px-4 py-3 text-sm font-medium text-gray-800 transition-[transform,box-shadow,border-color] duration-200 hover:-translate-y-0.5 dark:text-white"
              >
                <Icon name="grid" size="sm" class="text-primary-600 dark:text-primary-400" />
                {{ t('home.heroModelPlazaCta') }}
              </router-link>

              <router-link
                v-if="showModelPlazaEntry"
                to="/model-plaza?tab=video"
                data-testid="home-video-plaza-link"
                class="glass-card card-hover inline-flex items-center gap-1.5 rounded-xl border-indigo-200/70 px-4 py-3 text-sm font-medium text-indigo-800 transition-[transform,box-shadow,border-color] duration-200 hover:-translate-y-0.5 dark:border-indigo-400/25 dark:text-indigo-200"
              >
                <Icon name="play" size="sm" class="text-indigo-600 dark:text-indigo-300" />
                {{ t('home.heroVideoCta') }}
              </router-link>
            </div>

            <!-- Live Stats (reserved height prevents vertical layout jump on fetch) -->
            <div class="mt-5 flex min-h-[28px] flex-wrap items-center justify-center gap-2.5 lg:justify-start">
              <div
                v-if="liveLlmGroupCount > 0 || liveVideoModelCount > 0"
                class="flex flex-wrap items-center gap-2.5"
                data-testid="home-live-stats"
              >
                <span
                  v-if="liveLlmGroupCount > 0"
                  class="glass-card inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium tabular-nums text-gray-700 dark:text-dark-200"
                >
                  <span class="h-1.5 w-1.5 rounded-full bg-primary-500"></span>
                  {{ t('home.liveStats.llmGroups', { count: liveLlmGroupCount }) }}
                </span>
                <span
                  v-if="liveVideoModelCount > 0"
                  class="glass-card inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium tabular-nums text-gray-700 dark:text-dark-200"
                >
                  <span class="h-1.5 w-1.5 rounded-full bg-indigo-500"></span>
                  {{ t('home.liveStats.videoModels', { count: liveVideoModelCount }) }}
                </span>
              </div>
              <div
                v-else-if="plazaLoading"
                class="flex flex-wrap items-center gap-2.5"
                data-testid="home-live-stats-skeleton"
                aria-hidden="true"
              >
                <span class="h-[26px] w-24 animate-pulse rounded-full bg-gray-900/[0.06] dark:bg-white/[0.08]"></span>
                <span class="h-[26px] w-28 animate-pulse rounded-full bg-gray-900/[0.06] dark:bg-white/[0.08]"></span>
              </div>
            </div>
          </div>

          <!-- Right: Interactive Frosted-Glass Dual-Protocol Preview Card -->
          <div class="relative flex w-full flex-1 justify-center lg:justify-end">
            <div
              class="pointer-events-none absolute -inset-4 rounded-[2rem] bg-gradient-to-tr from-primary-500/20 via-indigo-500/15 to-cyan-400/20 blur-2xl dark:from-primary-500/25 dark:via-violet-500/20 dark:to-cyan-500/20"
              aria-hidden="true"
            ></div>
            <div
              class="glass-popover protocol-card relative w-full max-w-lg overflow-hidden rounded-3xl p-4 sm:p-5"
              data-testid="hero-protocol-card"
            >
              <!-- Segmented Toggle -->
              <div
                class="mb-4 grid grid-cols-2 gap-1 rounded-2xl border border-gray-200/70 bg-gray-100/80 p-1 dark:border-white/10 dark:bg-dark-950/70"
                role="tablist"
              >
                <button
                  type="button"
                  role="tab"
                  data-testid="hero-protocol-llm"
                  :aria-selected="heroProtocol === 'llm'"
                  class="rounded-xl px-3 py-2 font-mono text-xs font-semibold transition"
                  :class="
                    heroProtocol === 'llm'
                      ? 'bg-white text-primary-700 shadow-sm dark:bg-dark-800 dark:text-primary-300'
                      : 'text-gray-500 hover:text-gray-800 dark:text-dark-400 dark:hover:text-white'
                  "
                  @click="heroProtocol = 'llm'"
                >
                  {{ t('home.protocolToggle.llm') }}
                </button>
                <button
                  type="button"
                  role="tab"
                  data-testid="hero-protocol-video"
                  :aria-selected="heroProtocol === 'video'"
                  class="rounded-xl px-3 py-2 font-mono text-xs font-semibold transition"
                  :class="
                    heroProtocol === 'video'
                      ? 'bg-white text-sky-700 shadow-sm dark:bg-dark-800 dark:text-sky-300'
                      : 'text-gray-500 hover:text-gray-800 dark:text-dark-400 dark:hover:text-white'
                  "
                  @click="heroProtocol = 'video'"
                >
                  {{ t('home.protocolToggle.video') }}
                </button>
              </div>

              <!-- Code Preview Surface -->
              <div class="rounded-2xl bg-slate-950 p-4 font-mono text-xs leading-relaxed text-slate-200 sm:p-5">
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
            </div>
          </div>
        </section>

        <!-- 4-Card Equal-Weight Bento Capabilities (cohesive monochrome-accented glass icons) -->
        <section class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4" data-testid="home-capabilities">
          <div
            class="glass-card card-hover group rounded-2xl p-5 transition-[transform,box-shadow,border-color] duration-200 hover:-translate-y-1"
          >
            <div
              class="mb-4 flex h-10 w-10 items-center justify-center rounded-xl border border-primary-500/20 bg-primary-500/10 text-primary-700 transition-transform group-hover:scale-105 dark:border-primary-400/20 dark:bg-primary-400/10 dark:text-primary-300"
            >
              <Icon name="server" size="md" />
            </div>
            <h3 class="text-base font-semibold tracking-[-0.02em] text-gray-900 dark:text-white">
              {{ t('home.capabilities.llmTitle') }}
            </h3>
            <p class="mt-2 text-xs leading-relaxed text-gray-600 dark:text-dark-300">
              {{ t('home.capabilities.llmDesc') }}
            </p>
          </div>

          <div
            class="glass-card card-hover group rounded-2xl p-5 transition-[transform,box-shadow,border-color] duration-200 hover:-translate-y-1"
          >
            <div
              class="mb-4 flex h-10 w-10 items-center justify-center rounded-xl border border-indigo-500/20 bg-indigo-500/10 text-indigo-700 transition-transform group-hover:scale-105 dark:border-indigo-400/20 dark:bg-indigo-400/10 dark:text-indigo-300"
            >
              <Icon name="play" size="md" />
            </div>
            <h3 class="text-base font-semibold tracking-[-0.02em] text-gray-900 dark:text-white">
              {{ t('home.capabilities.videoTitle') }}
            </h3>
            <p class="mt-2 text-xs leading-relaxed text-gray-600 dark:text-dark-300">
              {{ t('home.capabilities.videoDesc') }}
            </p>
          </div>

          <div
            class="glass-card card-hover group rounded-2xl p-5 transition-[transform,box-shadow,border-color] duration-200 hover:-translate-y-1"
          >
            <div
              class="mb-4 flex h-10 w-10 items-center justify-center rounded-xl border border-gray-300/70 bg-gray-900/[0.05] text-gray-700 transition-transform group-hover:scale-105 dark:border-white/10 dark:bg-white/[0.06] dark:text-gray-200"
            >
              <Icon name="shield" size="md" />
            </div>
            <h3 class="text-base font-semibold tracking-[-0.02em] text-gray-900 dark:text-white">
              {{ t('home.capabilities.failoverTitle') }}
            </h3>
            <p class="mt-2 text-xs leading-relaxed text-gray-600 dark:text-dark-300">
              {{ t('home.capabilities.failoverDesc') }}
            </p>
          </div>

          <div
            class="glass-card card-hover group rounded-2xl p-5 transition-[transform,box-shadow,border-color] duration-200 hover:-translate-y-1"
          >
            <div
              class="mb-4 flex h-10 w-10 items-center justify-center rounded-xl border border-gray-300/70 bg-gray-900/[0.05] text-gray-700 transition-transform group-hover:scale-105 dark:border-white/10 dark:bg-white/[0.06] dark:text-gray-200"
            >
              <Icon name="chart" size="md" />
            </div>
            <h3 class="text-base font-semibold tracking-[-0.02em] text-gray-900 dark:text-white">
              {{ t('home.capabilities.billingTitle') }}
            </h3>
            <p class="mt-2 text-xs leading-relaxed text-gray-600 dark:text-dark-300">
              {{ t('home.capabilities.billingDesc') }}
            </p>
          </div>
        </section>

        <!-- Dual Ecosystem Strip -->
        <section class="space-y-6">
          <div class="text-center">
            <h2 class="text-2xl font-bold tracking-[-0.025em] text-gray-900 dark:text-white">
              {{ t('home.providers.title') }}
            </h2>
            <p class="mt-2 text-sm text-gray-600 dark:text-dark-400">
              {{ t('home.providers.description') }}
            </p>
          </div>

          <div class="grid gap-5 lg:grid-cols-2">
            <!-- LLM Ecosystem -->
            <div
              class="glass-card flex flex-col justify-between rounded-3xl p-6"
            >
              <div>
                <h3 class="mb-4 flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-gray-500 dark:text-dark-300">
                  <span class="h-2 w-2 rounded-full bg-primary-500"></span>
                  {{ t('home.ecosystem.llmHeading') }}
                </h3>
                <div class="grid grid-cols-2 gap-2.5">
                  <div
                    v-for="item in llmEcosystem"
                    :key="item.name"
                    class="inline-flex items-center gap-2.5 rounded-xl border border-gray-200/80 bg-white/75 px-3.5 py-2.5 dark:border-white/10 dark:bg-dark-900/60"
                  >
                    <span
                      class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-primary-500/20 bg-primary-500/10 text-xs font-bold text-primary-700 dark:border-primary-400/20 dark:bg-primary-400/15 dark:text-primary-300"
                    >
                      {{ item.badge }}
                    </span>
                    <span class="truncate text-sm font-medium text-gray-800 dark:text-dark-100">{{ item.name }}</span>
                  </div>
                </div>
              </div>

              <div v-if="showModelPlazaEntry" class="mt-5 border-t border-gray-200/60 pt-4 dark:border-white/10">
                <router-link
                  to="/model-plaza?tab=llm"
                  data-testid="home-llm-plaza-link"
                  class="inline-flex items-center gap-1 text-xs font-medium text-primary-700 hover:text-primary-800 dark:text-primary-300 dark:hover:text-primary-200"
                >
                  {{ t('home.ecosystem.llmBrowse') }}
                  <Icon name="arrowRight" size="xs" />
                </router-link>
              </div>
            </div>

            <!-- Video Ecosystem -->
            <div
              class="glass-card flex flex-col justify-between rounded-3xl p-6"
            >
              <div>
                <h3 class="mb-4 flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-gray-500 dark:text-dark-300">
                  <span class="h-2 w-2 rounded-full bg-indigo-500"></span>
                  {{ t('home.ecosystem.videoHeading') }}
                </h3>
                <div class="flex flex-wrap gap-2.5">
                  <div
                    v-for="item in displayedVideoChips"
                    :key="item.name"
                    class="inline-flex items-center gap-2 rounded-xl border border-gray-200/80 bg-white/75 px-3.5 py-2 dark:border-white/10 dark:bg-dark-900/60"
                  >
                    <span class="text-sm font-medium text-gray-800 dark:text-dark-100">{{ item.name }}</span>
                    <span
                      v-if="item.count !== null"
                      class="rounded-md bg-indigo-500/10 px-1.5 py-0.5 text-[10px] font-semibold tabular-nums text-indigo-700 dark:bg-indigo-400/20 dark:text-indigo-200"
                    >
                      {{ item.count }}
                    </span>
                    <span
                      v-else
                      class="rounded-md bg-indigo-500/10 px-1.5 py-0.5 text-[10px] font-medium text-indigo-700 dark:bg-indigo-400/20 dark:text-indigo-200"
                    >
                      {{ t('home.ecosystem.videoAvailable') }}
                    </span>
                  </div>
                </div>
              </div>

              <div v-if="showModelPlazaEntry" class="mt-5 border-t border-gray-200/60 pt-4 dark:border-white/10">
                <router-link
                  to="/model-plaza?tab=video"
                  class="inline-flex items-center gap-1 text-xs font-medium text-indigo-700 hover:text-indigo-800 dark:text-indigo-300 dark:hover:text-indigo-200"
                >
                  {{ t('home.ecosystem.videoBrowse') }}
                  <Icon name="arrowRight" size="xs" />
                </router-link>
              </div>
            </div>
          </div>
        </section>
      </div>
    </main>

    <!-- Footer -->
    <footer class="relative z-10 border-t border-white/50 px-6 py-8 dark:border-white/10">
      <div
        class="mx-auto flex max-w-6xl flex-col items-center justify-center gap-4 text-center sm:flex-row sm:text-left"
      >
        <p class="text-sm text-gray-500 dark:text-dark-400">
          &copy; {{ currentYear }} {{ siteName }}. {{ t('home.footer.allRightsReserved') }}
        </p>
        <div class="flex items-center gap-4">
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="text-sm text-gray-500 transition-colors hover:text-gray-700 dark:text-dark-400 dark:hover:text-white"
          >
            {{ t('home.docs') }}
          </a>
          <a
            :href="githubUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="text-sm text-gray-500 transition-colors hover:text-gray-700 dark:text-dark-400 dark:hover:text-white"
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
const brandInitial = computed(() => siteName.value.trim().charAt(0).toUpperCase() || 'A')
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
.protocol-card {
  transition: transform 0.25s ease, box-shadow 0.25s ease;
}

@media (hover: hover) and (pointer: fine) {
  .protocol-card:hover {
    transform: translateY(-2px);
  }
}

@media (prefers-reduced-motion: reduce) {
  .protocol-card {
    transition: none;
  }
  .protocol-card:hover {
    transform: none;
  }
}
</style>
