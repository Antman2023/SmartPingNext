<template>
  <div
    ref="configRoot"
    v-loading="loadingConfig || saving || cloudBusy"
    :element-loading-text="saving ? $t('common.saving') : $t('common.loading')"
    class="page-shell config-view"
  >
    <div class="page-header">
      <div class="page-heading">
        <span class="page-eyebrow">{{ $t('config.title') }}</span>
        <h1 class="page-title">{{ $t('config.title') }}</h1>
        <p class="page-subtitle">{{ $t('config.subtitle') }}</p>
      </div>

      <div class="page-actions">
        <div class="page-kpis">
          <div class="page-kpi">
            <span class="page-kpi__label">{{ $t('common.node') }}</span>
            <strong class="page-kpi__value">{{ networkList.length }}</strong>
          </div>
          <div class="page-kpi">
            <span class="page-kpi__label">{{ $t('common.probes') }}</span>
            <strong class="page-kpi__value">{{ smartpingCount }}</strong>
          </div>
          <div class="page-kpi">
            <span class="page-kpi__label">{{ $t('common.provinces') }}</span>
            <strong class="page-kpi__value">{{ provinceCount }}</strong>
          </div>
        </div>
      </div>
    </div>

    <section
      v-if="configError && !configLoaded"
      class="surface-panel empty-state config-view__load-error"
    >
      <el-icon class="config-view__load-error-icon text-danger"><Warning /></el-icon>
      <span>{{ $t('common.configLoadFailedNetwork') }}</span>
      <el-button size="small" @click="loadConfig">{{ $t('common.retry') }}</el-button>
    </section>

    <div v-else class="config-view__grid">
      <div class="config-view__rail">
        <section class="surface-panel">
          <div class="surface-panel__header">
            <div>
              <h2 class="surface-panel__title">{{ $t('config.saveConfig') }}</h2>
              <p class="surface-panel__description">{{ $t('config.subtitle') }}</p>
            </div>
            <div class="config-view__save-meta">
              <span
                v-if="configLoaded"
                class="config-view__save-state"
                :class="{ 'is-dirty': isDirty }"
                aria-live="polite"
              >
                <el-icon>
                  <EditPen v-if="isDirty" />
                  <CircleCheck v-else />
                </el-icon>
                {{ isDirty ? $t('config.unsaved') : $t('config.saved') }}
              </span>
              <el-tooltip :content="$t('config.viewRawConfig')">
                <el-link
                  type="primary"
                  :href="configUrl"
                  target="_blank"
                  :aria-label="$t('config.viewRawConfig')"
                  :title="$t('config.viewRawConfig')"
                >
                  <el-icon><Document /></el-icon>
                </el-link>
              </el-tooltip>
            </div>
          </div>

          <div class="control-row">
            <el-input
              v-model="password"
              type="password"
              :disabled="!configReady || saving || importExportBusy || (!isDirty && !cloudMode)"
              :placeholder="$t('common.password')"
              @keyup.enter="isDirty && handleSave()"
            />
            <el-button
              type="primary"
              :loading="saving"
              :disabled="!configReady || saving || importExportBusy || !isDirty"
              @click="handleSave"
              >{{ $t('common.save') }}</el-button
            >
          </div>
          <div
            v-if="currentValidationIssue"
            id="config-validation-summary"
            class="config-view__validation"
            role="alert"
            aria-live="assertive"
            tabindex="-1"
          >
            <el-icon><Warning /></el-icon>
            <span>{{ validationIssueMessage }}</span>
          </div>
        </section>

        <section class="surface-panel config-view__stack">
          <div class="surface-panel__header">
            <h2 class="surface-panel__title">{{ $t('config.mode') }}</h2>
            <div class="mode-options">
              <label v-for="mode in ['local', 'cloud']" :key="mode">
                <input
                  type="radio" name="mode" :checked="(formConfig.Mode.Type || 'local') === mode"
                  :disabled="!configReady" @change="chooseMode(mode)" />
                {{ mode === 'local' ? $t('config.local') : $t('config.cloud') }}
              </label>
            </div>
          </div>
          <template v-if="cloudMode">
            <div class="mode-options">
              <label v-for="role in ['managed', 'subscriber']" :key="role">
                <input
                  type="radio" name="cloud-role" :checked="cloudRole === role"
                  :disabled="!configReady || saving || cloudBusy" @change="chooseRole(role)" />
                {{ role === 'managed' ? $t('config.managed') : $t('config.subscriber') }}
              </label>
            </div>
            <p class="surface-panel__description">{{ cloudRole === 'managed' ? $t('config.managedHint') : $t('config.subscriberHint') }}</p>
            <label for="cloud-url">{{ $t('config.endpoint') }}</label>
            <el-input
              id="cloud-url" v-model.trim="formConfig.Mode.Endpoint" type="password"
              autocomplete="new-password" show-password :placeholder="formConfig.Mode.EndpointConfigured === 'true' ? $t('config.keepEndpoint') : 'https://…/config.json'"
              @input="changeEndpoint" />
            <template v-if="cloudRole === 'subscriber'">
              <label for="cloud-template">{{ $t('config.templates') }}</label>
              <input
                id="cloud-template" class="ip-select" list="cloud-templates" maxlength="64"
                :value="formConfig.Mode.Template || ''" :placeholder="$t('config.customTargets')"
                :disabled="!configReady || cloudBusy || saving"
                @input="chooseTemplate(($event.target as HTMLInputElement).value)" />
              <datalist id="cloud-templates">
                <option v-for="name in discoveredTemplates" :key="name" :value="name" />
              </datalist>
              <p class="surface-panel__description">{{ $t('config.templateChoice') }}</p>
            </template>
            <template v-if="switchingToManaged">
              <label for="managed-node">{{ $t('config.managedNode') }}</label>
              <select id="managed-node" v-model="managedNode" class="ip-select" :disabled="saving || cloudBusy">
                <option value="">{{ $t('config.autoIdentity') }} · {{ formConfig.Addr }}</option>
                <option v-for="node in managedCandidates" :key="node.Addr" :value="node.Addr">
                  {{ displayName(node.Name) }} · {{ node.Addr }}{{ node.AlternateAddr ? ' / ' + node.AlternateAddr : '' }}
                </option>
              </select>
              <p class="surface-panel__description">{{ $t('config.managedNodeHint') }}</p>
            </template>
            <details :key="cloudRole">
              <summary>{{ $t('config.advancedCloud') }}</summary>
              <div class="local-preferences" role="group" :aria-label="$t('config.keepLocal')">
                <span>{{ $t('config.keepLocal') }}</span>
                <label>
                  <input v-model="formConfig.Mode.KeepLocalOrder" type="checkbox" true-value="true" false-value="false" />
                  {{ $t('config.keepLocalOrder') }}
                </label>
                <label>
                  <input v-model="formConfig.Mode.KeepLocalPing" type="checkbox" true-value="true" false-value="false" />
                  {{ $t('config.keepLocalPing') }}
                </label>
                <label>
                  <input v-model="formConfig.Mode.KeepLocalTopology" type="checkbox" true-value="true" false-value="false" />
                  {{ $t('config.topoConfig') }}
                </label>
              </div>
            </details>
            <p class="surface-panel__description">{{ $t('config.cloudHint') }}</p>
            <div v-if="!isDirty" role="status">
              {{ cloudStatus }}
              <div class="surface-panel__description">
                {{ $t('config.lastSuccess') }} · {{ formConfig.Mode.LastSuccTime || '—' }}
              </div>
            </div>
            <p class="surface-panel__description">{{ $t('config.cloudPassword') }}</p>
            <div class="control-row">
              <el-button
                size="small" :disabled="!configReady || importExportBusy || saving"
                @click="runCloud('test')">{{ $t('config.testCloud') }}</el-button>
              <el-button
                size="small" :disabled="!configReady || isDirty || importExportBusy || saving"
                @click="runCloud('sync')">{{ $t('config.syncNow') }}</el-button>
              <el-button
                size="small" :disabled="!configReady || isDirty || importExportBusy || saving"
                @click="loadConfig">{{ $t('config.refreshStatus') }}</el-button>
            </div>
            <p class="surface-panel__description">{{ $t('config.cloudExport') }}</p>
          </template>
        </section>

        <section id="config-base-settings" class="surface-panel" tabindex="-1">
          <div class="surface-panel__header">
            <div>
              <h2 class="surface-panel__title">{{ $t('config.importExport') }}</h2>
              <p class="surface-panel__description">{{ $t('config.importExportHint') }}</p>
            </div>
          </div>

          <div class="config-view__stack">
            <el-input
              v-model="importExportPassword"
              type="password"
              :disabled="!configReady || importExportBusy || saving"
              :placeholder="$t('common.password')"
            />
            <div class="control-row">
              <el-button
                :loading="exporting"
                :disabled="!configReady || importExportBusy || saving"
                @click="handleExport"
                >{{ $t('config.exportConfig') }}</el-button
              >
              <el-upload
                :auto-upload="false"
                :show-file-list="false"
                :disabled="!configReady || importExportBusy || saving"
                accept=".json"
                :on-change="handleImportFile"
              >
                <el-button :loading="importing" :disabled="!configReady || importExportBusy || saving">{{
                  $t('config.importConfig')
                }}</el-button>
              </el-upload>
            </div>
          </div>
        </section>

        <section class="surface-panel" :inert="cloudMode">
          <div class="surface-panel__header">
            <div>
              <h2 class="surface-panel__title">{{ $t('config.baseConfig') }}</h2>
              <p class="surface-panel__description">
                {{ $t('config.base') }} / {{ $t('config.pingTopology') }}
              </p>
            </div>
          </div>

          <el-form label-position="top" class="config-view__form">
            <div class="config-view__group">
              <h3>{{ $t('config.base') }}</h3>
              <div class="grid-3">
                <el-form-item
                  :label="$t('config.timeout')"
                  :error="validationErrorFor('config.validationTimeout')"
                >
                  <el-input-number
                    id="config-timeout"
                    v-model="formConfig.Base.Timeout"
                    class="config-view__number-input"
                    :min="CONFIG_LIMITS.timeout.min"
                    :max="CONFIG_LIMITS.timeout.max"
                    controls-position="right"
                  />
                </el-form-item>
                <el-form-item
                  :label="$t('config.pageRefresh')"
                  :error="validationErrorFor('config.validationRefresh')"
                >
                  <el-input-number
                    id="config-refresh"
                    v-model="formConfig.Base.Refresh"
                    class="config-view__number-input"
                    :min="CONFIG_LIMITS.refresh.min"
                    :max="CONFIG_LIMITS.refresh.max"
                    controls-position="right"
                  />
                </el-form-item>
                <el-form-item
                  :label="$t('config.dataArchive')"
                  :error="validationErrorFor('config.validationArchive')"
                >
                  <el-input-number
                    id="config-archive"
                    v-model="formConfig.Base.Archive"
                    class="config-view__number-input"
                    :min="CONFIG_LIMITS.archive.min"
                    :max="CONFIG_LIMITS.archive.max"
                    controls-position="right"
                  />
                </el-form-item>
              </div>
            </div>

            <div class="config-view__group">
              <h3>{{ $t('config.pingTopology') }}</h3>
              <div class="grid-3">
                <el-form-item :label="$t('config.alertSound')">
                  <el-input v-model="formConfig.Topology.Tsound" />
                </el-form-item>
                <el-form-item
                  :label="$t('config.lineWidth')"
                  :error="validationErrorFor('config.validationLineWidth')"
                >
                  <el-input-number
                    id="config-topology-line"
                    :model-value="Number(formConfig.Topology.Tline)"
                    class="config-view__number-input"
                    :min="CONFIG_LIMITS.topologyLine.min"
                    :max="CONFIG_LIMITS.topologyLine.max"
                    :step="0.5"
                    controls-position="right"
                    @update:model-value="updateTopologyNumber('Tline', $event)"
                  />
                </el-form-item>
                <el-form-item
                  :label="$t('config.symbolSize')"
                  :error="validationErrorFor('config.validationSymbolSize')"
                >
                  <el-input-number
                    id="config-topology-symbol"
                    :model-value="Number(formConfig.Topology.Tsymbolsize)"
                    class="config-view__number-input"
                    :min="CONFIG_LIMITS.topologySymbol.min"
                    :max="CONFIG_LIMITS.topologySymbol.max"
                    controls-position="right"
                    @update:model-value="updateTopologyNumber('Tsymbolsize', $event)"
                  />
                </el-form-item>
              </div>
            </div>

            <div class="config-view__group">
              <h3>{{ $t('config.checkTools') }}</h3>
              <el-form-item
                :label="$t('config.rateLimit')"
                :error="validationErrorFor('config.validationToolLimit')"
              >
                <el-input-number
                  id="config-tool-limit"
                  v-model="formConfig.Toollimit"
                  class="config-view__number-input"
                  :min="CONFIG_LIMITS.toolLimit.min"
                  :max="CONFIG_LIMITS.toolLimit.max"
                  controls-position="right"
                />
              </el-form-item>
            </div>

            <div id="config-auth-settings" class="config-view__group" tabindex="-1">
              <h3>{{ $t('config.authManagement') }}</h3>
              <el-form-item
                :label="$t('config.ipWhitelist')"
                :error="
                  validationErrorFor('config.validationAuthAddress', 'config.validationAuthLimit')
                "
              >
                <el-input id="config-auth-list" v-model="formConfig.Authiplist" />
              </el-form-item>
            </div>
          </el-form>
        </section>
      </div>

      <div class="config-view__main">
        <section id="config-network-settings" class="surface-panel" tabindex="-1">
          <div class="surface-panel__header">
            <div>
              <h2 class="surface-panel__title">{{ $t('config.pingNetwork') }}</h2>
              <p class="surface-panel__description">
                {{ networkList.length }} {{ $t('common.node') }}
              </p>
            </div>
            <el-button v-if="!cloudMode" :disabled="!configReady" @click="showAddNode">{{ $t('config.addNode') }}</el-button>
          </div>

          <div v-if="canSort" class="control-row node-sort">
            <span>{{ $t('config.sortNodes') }}</span>
            <el-button size="small" @click="sortNodes('Name')">{{ $t('config.nodeName') }}</el-button>
            <el-button size="small" @click="sortNodes('Addr')">IP</el-button>
            <el-button size="small" @click="sortNodes('reset')">{{ $t('config.resetOrder') }}</el-button>
          </div>
          <div class="table-scroll">
            <el-table :data="networkList" row-key="Addr" stripe style="width: 100%">
              <el-table-column :label="$t('config.order')" width="96">
                <template #default="{ row, $index }">
                  <span v-if="!canSort">{{ $index + 1 }}</span>
                  <div v-else class="order-controls" @dragover.prevent @drop.prevent="moveNode(dragAddress, $index)">
                    <span
                      draggable="true" :title="$t('config.dragNode')"
                      @dragstart="dragAddress = row.Addr" @dragend="dragAddress = ''">⠿</span>
                    <select
                      :aria-label="$t('config.order') + ' · ' + displayName(row.Name)"
                      @change="changeOrder($event, row.Addr)"
                    >
                      <option value="" disabled selected>{{ $index + 1 }}</option>
                      <option
                        v-for="(position, i) in [0, $index - 1, $index + 1, networkList.length - 1]"
                        :key="i"
                        :value="position"
                        :disabled="position < 0 || position >= networkList.length || position === $index"
                      >{{ moveLabels[i] }}</option>
                    </select>
                  </div>
                </template>
              </el-table-column>
              <el-table-column prop="Name" :label="$t('config.nodeName')" min-width="108" />
              <el-table-column :label="$t('config.nodeIP')" min-width="150">
                <template #default="{ row }">
                  <div>{{ row.Addr }}</div>
                  <div v-if="row._original.AlternateAddr">{{ row._original.AlternateAddr }}</div>
                </template>
              </el-table-column>
              <el-table-column width="98" align="center">
                <template #header>
                  <el-tooltip :content="$t('config.probeHint')" placement="top">
                    <span tabindex="0">{{ $t('config.probe') }} ⓘ</span>
                  </el-tooltip>
                </template>
                <template #default="{ row }">
                  <el-checkbox
                    v-model="row._original.Smartping"
                    :disabled="cloudMode || row.isSelf"
                    :aria-label="$t('config.toggleSmartping', { name: displayName(row.Name) })"
                  />
                </template>
              </el-table-column>
              <el-table-column :label="$t('common.operation')" width="294">
                <template #default="{ row }">
                  <div class="node-actions">
                    <el-button v-if="!cloudMode || row.isSelf" size="small" @click="showEditNode(row as NetworkListItem)">{{
                      $t('common.edit')
                    }}</el-button>
                    <el-button
                      size="small"
                      :disabled="cloudMode ? (!row.isSelf || formConfig.Mode.KeepLocalPing !== 'true') : (!row.isSelf && !row._original.Smartping)"
                      @click="editPingConfig(row as NetworkListItem)"
                    >
                      {{ $t('config.pingConfig') }}
                    </el-button>
                    <el-button
                      v-if="!cloudMode || row.isSelf"
                      size="small"
                      :disabled="cloudMode ? formConfig.Mode.KeepLocalTopology !== 'true' : !row.isSelf && !row._original.Smartping"
                      @click="editTopoConfig(row as NetworkListItem)"
                    >
                      {{ $t('config.topoConfig') }}
                    </el-button>
                  </div>
                </template>
              </el-table-column>
              <el-table-column width="70" align="center" fixed="right">
                <template #default="{ row }">
                  <el-button
                    v-if="!cloudMode && !row.isSelf"
                    type="danger"
                    size="small"
                    :icon="Delete"
                    circle
                    :aria-label="$t('config.deleteNodeLabel', { name: displayName(row.Name) })"
                    :title="$t('config.deleteNodeLabel', { name: displayName(row.Name) })"
                    @click="deleteNode(row as NetworkListItem)"
                  />
                </template>
              </el-table-column>
            </el-table>
          </div>
        </section>

        <section v-if="!cloudMode" class="surface-panel config-view__stack">
          <div class="surface-panel__header">
            <h2 class="surface-panel__title">{{ $t('config.templates') }}</h2>
            <el-button :disabled="!configReady || (formConfig.ProbeTemplates?.length || 0) >= 64" @click="addTemplate">
              {{ $t('config.addTemplate') }}
            </el-button>
          </div>
          <p class="surface-panel__description">{{ $t('config.templateHint') }}</p>
          <details
            v-for="(item, index) in formConfig.ProbeTemplates" :key="index" class="probe-template" :open="activeTemplate === index"
            @toggle="toggleTemplate(index, ($event.target as HTMLDetailsElement).open)">
            <summary>{{ item.Name || $t('config.templateName') }} · {{ item.Ping.length }}</summary>
            <div class="control-row">
              <el-input v-model="item.Name" maxlength="64" :placeholder="$t('config.templateName')" />
              <el-button type="danger" plain @click="formConfig.ProbeTemplates?.splice(index, 1)">{{ $t('common.delete') }}</el-button>
            </div>
            <div v-if="activeTemplate === index" class="template-targets">
              <label v-for="target in templateTargets" :key="target.ip">
                <input v-model="item.Ping" type="checkbox" :value="target.ip" />
                {{ target.name }} · {{ target.ip }}
              </label>
            </div>
          </details>
        </section>

        <section id="config-mapping-settings" :inert="cloudMode" class="surface-panel" tabindex="-1">
          <div class="surface-panel__header">
            <div>
              <h2 class="surface-panel__title">{{ $t('config.chinaMapNetwork') }}</h2>
              <p class="surface-panel__description">
                {{ provinceCount }} {{ $t('common.provinces') }}
              </p>
            </div>
            <el-button :disabled="!configReady" @click="showAddChinaMap">{{ $t('config.addProvince') }}</el-button>
          </div>

          <div class="config-view__province-grid">
            <button
              v-for="(provData, prov) in formConfig.Chinamap"
              :key="prov"
              type="button"
              class="surface-panel surface-panel--tight config-view__province"
              @click="editChinaMap(prov as string)"
            >
              <strong>{{ prov }}</strong>
              <span>{{ $t('mapping.telecom') }} {{ provData.ctcc?.length || 0 }}</span>
              <span>{{ $t('mapping.unicom') }} {{ provData.cucc?.length || 0 }}</span>
              <span>{{ $t('mapping.mobile') }} {{ provData.cmcc?.length || 0 }}</span>
              <template v-for="(ips, key) in provData" :key="key">
                <span v-if="String(key).startsWith('line:')">{{ String(key).slice(5) }} {{ ips.length }}</span>
              </template>
            </button>
          </div>
        </section>
      </div>
    </div>

    <el-dialog v-model="addNodeVisible" :title="$t('config.newNode')" width="420px">
      <el-form label-position="top">
        <el-form-item :label="$t('config.nodeName')">
          <el-input v-model="newNodeName" :placeholder="$t('config.pleaseEnterNodeName')" />
        </el-form-item>
        <el-form-item :label="$t('config.nodeIP')">
          <el-input v-model="newNodeAddr" :placeholder="$t('config.pleaseEnterIP')" />
        </el-form-item>
        <el-form-item :label="$t('common.alternateIP')">
          <el-input v-model.trim="newAlternate" :placeholder="newNodeAddr.includes(':') ? 'IPv4' : 'IPv6'" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="addNodeVisible = false">{{ $t('common.cancel') }}</el-button>
        <el-button type="primary" :disabled="!configReady" @click="addNode">{{ $t('config.tempSave') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="editNodeVisible" :title="$t('config.editNode')" width="420px">
      <el-form label-position="top">
        <el-form-item :label="$t('config.nodeName')">
          <el-input v-model="editNodeName" :placeholder="$t('config.pleaseEnterNodeName')" />
        </el-form-item>
        <el-form-item :label="$t('config.nodeIP')">
          <el-input v-model="editNodeAddr" :disabled="cloudMode" :placeholder="$t('config.pleaseEnterIP')" />
        </el-form-item>
        <el-form-item :label="$t('common.alternateIP')">
          <el-input v-model.trim="editAlternate" :disabled="cloudMode" :placeholder="editNodeAddr.includes(':') ? 'IPv4' : 'IPv6'" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editNodeVisible = false">{{ $t('common.cancel') }}</el-button>
        <el-button type="primary" @click="saveEditNode">{{ $t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="pingConfigVisible" :title="$t('config.pingConfig')" width="min(560px, 94vw)">
      <p class="config-view__dialog-tip">
        {{ $t('config.selectPingTargets', { name: currentPingNode?.node.Name }) }}
      </p>
      <select v-model="pingFamily" class="ip-select" :aria-label="$t('common.ipFamily')">
          <option value="">{{ $t('common.allFamilies') }}</option>
          <option value="v4">IPv4</option>
          <option value="v6">IPv6</option>
        </select>
      <span v-if="pingFamily"> {{ $t('common.familyHint') }}</span>
      <target-selection-toolbar
        v-model="pingTargetQuery"
        :disabled="!configReady"
        :has-matches="visiblePingTargets.length > 0"
        :selected-count="selectedPingTargetCount"
        @select="updateTargetSelection(visiblePingTargets, $event)"
      />
      <div class="table-scroll">
        <el-table
          :data="visiblePingTargets"
          :empty-text="pingTargetQuery.trim() ? $t('config.noMatchingTargets') : undefined"
          row-key="Addr"
          stripe
          max-height="420"
        >
          <el-table-column prop="Name" :label="$t('config.nodeName')" min-width="150" />
          <el-table-column prop="Addr" :label="$t('config.nodeIP')" min-width="150" />
          <el-table-column :label="$t('common.enable')" width="90" align="center">
            <template #default="{ row }">
              <el-checkbox
                v-model="row.enabled"
                :aria-label="$t('config.toggleTargetSelection', { name: row.Name, address: row.Addr })"
              />
            </template>
          </el-table-column>
        </el-table>
      </div>
      <template #footer>
        <el-button @click="pingConfigVisible = false">{{ $t('common.cancel') }}</el-button>
        <el-button type="primary" @click="savePingConfig">{{ $t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="topoConfigVisible"
      :title="$t('config.topoConfig')"
      width="min(960px, 94vw)"
    >
      <p class="config-view__dialog-tip">
        {{ $t('config.selectTopoTargets', { name: currentTopoNode?.node.Name }) }}
      </p>
      <target-selection-toolbar
        v-model="topoTargetQuery"
        :disabled="!configReady"
        :has-matches="visibleTopoTargets.length > 0"
        :selected-count="selectedTopoTargetCount"
        @select="updateTargetSelection(visibleTopoTargets, $event)"
      />
      <div class="table-scroll">
        <el-table
          :data="visibleTopoTargets"
          :empty-text="topoTargetQuery.trim() ? $t('config.noMatchingTargets') : undefined"
          row-key="Addr"
          stripe
          max-height="460"
        >
          <el-table-column prop="Name" :label="$t('config.nodeName')" min-width="130" />
          <el-table-column prop="Addr" :label="$t('config.nodeIP')" width="140" />
          <el-table-column :label="$t('common.enable')" width="75" align="center">
            <template #default="{ row }">
              <el-checkbox
                v-model="row.enabled"
                :aria-label="$t('config.toggleTargetSelection', { name: row.Name, address: row.Addr })"
              />
            </template>
          </el-table-column>
          <el-table-column :label="$t('config.checkWindow')" width="145">
            <template #default="{ row }">
              <el-input-number
                v-model="row.checkSeconds"
                class="config-view__number-input"
                :disabled="!row.enabled"
                :min="60"
                :max="86400"
                :step="60"
                :step-strictly="true"
                controls-position="right"
                size="small"
                @change="
                  row.occurrenceCount = Math.min(
                    row.occurrenceCount,
                    maxOccurrenceCount(row.checkSeconds)
                  )
                "
              />
            </template>
          </el-table-column>
          <el-table-column :label="$t('config.occurrenceThreshold')" width="125">
            <template #default="{ row }">
              <el-input-number
                v-model="row.occurrenceCount"
                class="config-view__number-input"
                :disabled="!row.enabled"
                :min="1"
                :max="maxOccurrenceCount(row.checkSeconds)"
                controls-position="right"
                size="small"
              />
            </template>
          </el-table-column>
          <el-table-column :label="$t('config.avgDelayThreshold')" width="135">
            <template #default="{ row }">
              <el-input-number
                v-model="row.avgDelay"
                class="config-view__number-input"
                :disabled="!row.enabled"
                :min="1"
                :max="60000"
                controls-position="right"
                size="small"
              />
            </template>
          </el-table-column>
          <el-table-column :label="$t('config.lossThreshold')" width="115">
            <template #default="{ row }">
              <el-input-number
                v-model="row.lossPercent"
                class="config-view__number-input"
                :disabled="!row.enabled"
                :min="0"
                :max="100"
                controls-position="right"
                size="small"
              />
            </template>
          </el-table-column>
        </el-table>
      </div>
      <template #footer>
        <el-button @click="topoConfigVisible = false">{{ $t('common.cancel') }}</el-button>
        <el-button type="primary" @click="saveTopoConfig">{{ $t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog
      v-model="chinaMapVisible"
      :title="
        currentProvince
          ? $t('config.chinaMapConfig', { province: currentProvince })
          : $t('config.chinaMapConfig', { province: '' })
      "
      width="640px"
    >
      <div class="control-row">
        <el-input v-model="lineName" :placeholder="$t('common.networkLine') + ' · CN2 / CERNET'" @keyup.enter="addLine" />
        <el-button @click="addLine">{{ $t('common.addLine') }}</el-button>
      </div>
      <el-tabs v-model="chinaMapTab" @tab-remove="removeLine(String($event))">
        <el-tab-pane :label="`${$t('mapping.telecom')} (CTCC)`" name="ctcc">
          <el-form-item class="config-view__ip-editor" :error="chinaMapValidationError('ctcc')">
            <el-input
              v-model="chinaMapIps.ctcc"
              type="textarea"
              :rows="6"
              :placeholder="$t('config.eachLineOneIP')"
              @input="clearChinaMapValidation('ctcc')"
            />
          </el-form-item>
        </el-tab-pane>
        <el-tab-pane :label="`${$t('mapping.unicom')} (CUCC)`" name="cucc">
          <el-form-item class="config-view__ip-editor" :error="chinaMapValidationError('cucc')">
            <el-input
              v-model="chinaMapIps.cucc"
              type="textarea"
              :rows="6"
              :placeholder="$t('config.eachLineOneIP')"
              @input="clearChinaMapValidation('cucc')"
            />
          </el-form-item>
        </el-tab-pane>
        <el-tab-pane :label="`${$t('mapping.mobile')} (CMCC)`" name="cmcc">
          <el-form-item class="config-view__ip-editor" :error="chinaMapValidationError('cmcc')">
            <el-input
              v-model="chinaMapIps.cmcc"
              type="textarea"
              :rows="6"
              :placeholder="$t('config.eachLineOneIP')"
              @input="clearChinaMapValidation('cmcc')"
            />
          </el-form-item>
        </el-tab-pane>
        <el-tab-pane v-for="key in customLines" :key="key" :label="key.slice(5)" :name="key" closable>
          <el-form-item class="config-view__ip-editor" :error="chinaMapValidationError(key)">
            <el-input
v-model="chinaMapIps[key]" type="textarea" :rows="6"
              :placeholder="$t('config.eachLineOneIP')" @input="clearChinaMapValidation(key)" />
          </el-form-item>
        </el-tab-pane>
      </el-tabs>
      <template #footer>
        <el-button @click="chinaMapVisible = false">{{ $t('common.cancel') }}</el-button>
        <el-button v-if="currentProvince" type="danger" @click="deleteChinaMap">{{
          $t('config.deleteProvince')
        }}</el-button>
        <el-button type="primary" @click="saveChinaMap">{{ $t('common.confirm') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="addProvinceVisible" :title="$t('config.addProvince')" width="420px">
      <el-form label-position="top">
        <el-form-item :label="$t('config.nodeName')">
          <el-input v-model="newProvinceName" :placeholder="$t('config.provinceExample')" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="addProvinceVisible = false">{{ $t('common.cancel') }}</el-button>
        <el-button type="primary" :disabled="!configReady" @click="addProvince">{{ $t('common.confirm') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, shallowRef } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { useI18n } from 'vue-i18n'
import '@/plugins/elementPlusConfigStyles'
import { CircleCheck, Delete, Document, EditPen, Warning } from '@element-plus/icons-vue'
import {
  ElCheckbox,
  ElDialog,
  ElForm,
  ElFormItem,
  ElInput,
  ElInputNumber,
  ElLink,
  ElMessage,
  ElMessageBox,
  ElTabPane,
  ElTable,
  ElTableColumn,
  ElTabs,
  ElTooltip,
  ElUpload,
  type UploadFile
} from 'element-plus'
import TargetSelectionToolbar from '@/components/common/TargetSelectionToolbar.vue'
import { useConfigStore } from '@/stores/config'
import { orderedAddresses, orderedNodes } from '@/utils/configResponse'
import { createConfigDraft } from '@/utils/configDraft'
import { isRequestCanceled } from '@/api'
import { cloudAction, getConfigUrl, verifyConfigPassword, type PasswordVerificationResult } from '@/api/config'
import {
  CONFIG_LIMITS,
  isValidNodeIP,
  nodeIPKey,
  validAlternate,
  validLineName,
  validateConfigForEdit,
  type ConfigValidationIssue
} from '@/utils/configValidation'
import { displayName } from '@/utils/format'
import type { Config, NetworkMember, TopologyConfig } from '@/types'

const { t } = useI18n()
const configStore = useConfigStore()
const configUrl = getConfigUrl()
const password = ref('')
const importExportPassword = ref('')
const loadingConfig = ref(false)
const configError = ref(false)
const configLoaded = ref(false)
const configReady = computed(() => configLoaded.value && !loadingConfig.value)
const savedSnapshot = ref('')
const saving = ref(false)
const exporting = ref(false)
const importing = ref(false)
const cloudBusy = ref(false)
const importExportBusy = computed(() => exporting.value || importing.value || cloudBusy.value)
let isUnmounted = false
let configRequestId = 0
let saveAbortController: AbortController | null = null
let passwordVerificationAbortController: AbortController | null = null

const configRoot = shallowRef<HTMLElement | null>(null)
const formConfig = createConfigDraft({
  Ver: '',
  Port: 8899,
  Name: '',
  Addr: '',
  Mode: {},
  Base: { Timeout: 3, Refresh: 5, Archive: 30 },
  Topology: { Tsound: '', Tline: '2', Tsymbolsize: '50' },
  Network: {},
  Chinamap: {},
  Toollimit: 0,
  Authiplist: ''
})

const cloudMode = computed(() => formConfig.Mode.Type === 'cloud')
const cloudRole = computed(() => formConfig.Mode.Role || (formConfig.Mode.Template ? 'subscriber' : 'managed'))
const wasSubscriber = ref(false)
const managedNode = ref('')
const switchingToManaged = computed(() => cloudMode.value && wasSubscriber.value && cloudRole.value === 'managed')
const managedCandidates = computed(() => orderedNodes(formConfig.Network)
  .map(([, node]) => node)
  .filter(node => node.Smartping && node.Addr !== formConfig.Addr &&
    !node.Addr.startsWith('127.') && nodeIPKey(node.Addr) !== '[::1]'))
function changeEndpoint() {
  managedNode.value = ''
  discoveredTemplates.value = []
  formConfig.Mode.Role = cloudRole.value
}
function chooseMode(mode: string) {
  formConfig.Mode.Type = mode
  if (mode === 'cloud' && !formConfig.Mode.Role && !formConfig.Mode.Template) formConfig.Mode.Role = 'managed'
}
function chooseRole(role: string) {
  managedNode.value = ''
  formConfig.Mode.Role = role
  chooseTemplate('')
  const keep = role === 'subscriber' ? 'true' : 'false'
  for (const key of ['KeepLocalOrder', 'KeepLocalPing', 'KeepLocalTopology']) formConfig.Mode[key] = keep
}
const canSort = computed(() => !cloudMode.value || formConfig.Mode.KeepLocalOrder === 'true')
const discoveredTemplates = ref<string[]>([])
function chooseTemplate(name: string) {
  if (cloudRole.value === 'subscriber') {
    formConfig.Mode.Role = 'subscriber'
    formConfig.Mode.KeepLocalPing = name ? 'false' : 'true'
  }
  if (name) formConfig.Mode.Template = name
  else delete formConfig.Mode.Template
  delete formConfig.Mode.Status
  delete formConfig.Mode.LastError
  delete formConfig.Mode.LastSuccTime
}
const activeTemplate = ref(-1)
function toggleTemplate(index: number, open: boolean) {
  if (open) activeTemplate.value = index
  else if (activeTemplate.value === index) activeTemplate.value = -1
}
function addTemplate() {
  if (!configReady.value || cloudMode.value) return
  formConfig.ProbeTemplates ??= reactive([])
  formConfig.ProbeTemplates.push({ Name: '', Ping: [] })
  activeTemplate.value = formConfig.ProbeTemplates.length - 1
}
const templateTargets = computed(() => orderedNodes(formConfig.Network).flatMap(([, node]) =>
  orderedAddresses(node.Addr, node.AlternateAddr).flatMap(ip =>
    isValidNodeIP(ip) && !ip.startsWith('127.') && nodeIPKey(ip) !== '[::1]'
      ? [{ ip, name: node.Name }] : [])))

function cloudFailure(code: string | undefined, fallback: string) {
  if (code === 'cloud_identity') return t('config.missingIdentity')
  if (code === 'cloud_template') return t('config.missingTemplate')
  if (code === 'cloud_conflict') return t('config.templateConflict')
  if (code === 'cloud_invalid') return t('config.cloudInvalid')
  if (code === 'cloud_http') return t('config.cloudHTTP')
  if (code === 'cloud_network') return t('config.cloudNetwork')
  return fallback
}

const cloudStatus = computed(() => {
  if (formConfig.Mode.Status === 'true') return t('config.syncSuccess')
  if (formConfig.Mode.Status === 'false') return cloudFailure(formConfig.Mode.LastError, t('config.syncFailed'))
  return t('config.pending')
})

type NetworkListItem = {
  _original: NetworkMember
  Name: string
  Addr: string
  Smartping: boolean
  Ping: string[]
  Topology: TopologyConfig[]
  isSelf: boolean
}

const networkList = computed(() => {
  if (!formConfig.Network) {
    return []
  }

  return orderedNodes(formConfig.Network).map(([addr, network]) => ({
    _original: network,
    Name: cloudMode.value && addr === formConfig.Addr ? formConfig.Name : network.Name,
    Addr: addr,
    Smartping: network.Smartping,
    Ping: network.Ping,
    Topology: network.Topology,
    isSelf: addr === formConfig.Addr
  }))
})

const moveLabels = computed(() => [t('config.first'), t('config.up'), t('config.down'), t('config.last')])
const dragAddress = ref('')
function setOrder(rows: NetworkListItem[]) {
  if (!configReady.value || saving.value || isUnmounted) return
  rows.forEach((row, index) => { row._original.Order = index + 1 })
}

function changeOrder(event: Event, addr: string) {
  const select = event.target as HTMLSelectElement
  const position = Number(select.value)
  select.selectedIndex = 0
  moveNode(addr, position)
}

function moveNode(addr: string, to: number) {
  const rows = [...networkList.value]
  const from = rows.findIndex((node) => node.Addr === addr)
  if (from < 0 || from === to || to < 0 || to >= rows.length) return
  rows.splice(to, 0, rows.splice(from, 1)[0]!)
  setOrder(rows)
}

function sortNodes(key: 'Name' | 'Addr' | 'reset') {
  if (!configReady.value || saving.value || isUnmounted) return
  if (key === 'reset') {
    networkList.value.forEach((node) => { delete node._original.Order })
    return
  }
  const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })
  setOrder([...networkList.value].sort((a, b) => collator.compare(a[key], b[key])))
}

const smartpingCount = computed(() => networkList.value.filter((node) => node.Smartping).length)
const provinceCount = computed(() => Object.keys(formConfig.Chinamap || {}).length)

const serializeConfig = (value: Config): string =>
  JSON.stringify(value, (_key, item: unknown) => {
    if (typeof item === 'object' && item !== null && !Array.isArray(item)) {
      return Object.fromEntries(
        Object.entries(item as Record<string, unknown>).sort(([left], [right]) =>
          left < right ? -1 : left > right ? 1 : 0
        )
      )
    }
    return item
  })

const currentSnapshot = computed(() => serializeConfig(formConfig))
const isDirty = computed(() => configLoaded.value && currentSnapshot.value !== savedSnapshot.value)
const validationAttempted = ref(false)
const currentValidationIssue = computed(() =>
  validationAttempted.value ? validateConfigForEdit(formConfig) : null
)
const validationIssueMessage = computed(() => {
  const issue = currentValidationIssue.value
  return issue ? t(issue.key, issue.params ?? {}) : ''
})

const validationErrorFor = (...keys: string[]) => {
  const issue = currentValidationIssue.value
  return issue && keys.includes(issue.key) ? t(issue.key, issue.params ?? {}) : ''
}

const validationTargetIds: Record<string, string> = {
  'config.validationCloudEndpoint': 'cloud-url',
  'config.validationTimeout': 'config-timeout',
  'config.validationArchive': 'config-archive',
  'config.validationRefresh': 'config-refresh',
  'config.validationLineWidth': 'config-topology-line',
  'config.validationSymbolSize': 'config-topology-symbol',
  'config.validationToolLimit': 'config-tool-limit',
  'config.validationAuthAddress': 'config-auth-list',
  'config.validationAuthLimit': 'config-auth-list',
  'config.validationMappingAddress': 'config-mapping-settings',
  'config.validationMappingProvider': 'config-mapping-settings',
  'config.validationMappingLimit': 'config-mapping-settings'
}

const networkValidationKeys = new Set([
  'config.validationNodeName',
  'config.validationPort',
  'config.validationLocalAddress',
  'config.validationNetworkEmpty',
  'config.validationNetworkLimit',
  'config.validationLocalNodeMissing',
  'config.validationNodeAddress',
  'config.validationNamedNode',
  'config.validationTargetLimit',
  'config.validationPingTarget',
  'config.validationDuplicateTarget',
  'config.validationDuplicateTopologyTarget',
  'config.validationTopologyTarget',
  'config.validationTopologyRule'
])

let validationFocusRequestId = 0
const focusValidationIssue = async (validationIssue: ConfigValidationIssue) => {
  const requestId = ++validationFocusRequestId
  const sourceConfigRequestId = configRequestId
  await nextTick()
  if (isUnmounted || !configReady.value || saving.value || importExportBusy.value ||
    requestId !== validationFocusRequestId || sourceConfigRequestId !== configRequestId ||
    currentValidationIssue.value !== validationIssue) return

  const root = configRoot.value
  if (!root?.isConnected) return
  const targetId = networkValidationKeys.has(validationIssue.key)
    ? 'config-network-settings'
    : (validationTargetIds[validationIssue.key] ?? 'config-validation-summary')
  const target = root.querySelector<HTMLElement>(`#${targetId}`)
  if (!target) {
    return
  }

  target.scrollIntoView({
    behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth',
    block: 'center'
  })
  target.focus({ preventScroll: true })
}

const addNodeVisible = ref(false)
const newNodeName = ref('')
const newNodeAddr = ref('')
const newAlternate = ref('')
const newNodeNetwork = shallowRef<Config['Network'] | null>(null)

const editNodeVisible = ref(false)
const editNodeName = ref('')
const editNodeAddr = ref('')
const editAlternate = ref('')

interface NodeEditSession {
  network: Config['Network']
  node: NetworkMember
  addr: string
}
const currentNodeEdit = shallowRef<NodeEditSession | null>(null)
const captureNodeEdit = (row: NetworkListItem): NodeEditSession | null => {
  if (isUnmounted || !configReady.value) return null
  const node = formConfig.Network[row.Addr]
  return node && node === row._original ? { network: formConfig.Network, node, addr: row.Addr } : null
}
const isCurrentNodeEdit = (session: NodeEditSession | null): session is NodeEditSession =>
  !isUnmounted && configReady.value && session !== null &&
  formConfig.Network === session.network && session.network[session.addr] === session.node

interface TargetItem {
  _original: NetworkMember
  Name: string
  Addr: string
  enabled: boolean
}

interface TopologyTargetItem extends TargetItem {
  checkSeconds: number
  occurrenceCount: number
  avgDelay: number
  lossPercent: number
}

const filterTargets = <T extends TargetItem>(targets: T[], query: string): T[] => {
  const search = query.trim().toLowerCase()
  return search
    ? targets.filter((row) => row.Name.toLowerCase().includes(search) || row.Addr.toLowerCase().includes(search))
    : targets
}

const pingConfigVisible = ref(false)
const currentPingNode = shallowRef<NodeEditSession | null>(null)
const pingTargetList = ref<TargetItem[]>([])
const pingTargetQuery = ref('')
const pingFamily = ref('')
const visiblePingTargets = computed(() => filterTargets(pingTargetList.value, pingTargetQuery.value)
  .filter(({ Addr }) => !pingFamily.value || (
    Addr.includes(':') === (pingFamily.value === 'v6') &&
    !Addr.startsWith('127.') && nodeIPKey(Addr) !== '[::1]'
  )))
const selectedPingTargets = computed(() => pingTargetList.value.filter((row) => row.enabled))
const selectedPingTargetCount = computed(() => selectedPingTargets.value.length)

const topoConfigVisible = ref(false)
const currentTopoNode = shallowRef<NodeEditSession | null>(null)
const topoTargetList = ref<TopologyTargetItem[]>([])
const topoTargetQuery = ref('')
const visibleTopoTargets = computed(() => filterTargets(topoTargetList.value, topoTargetQuery.value))
const selectedTopoTargets = computed(() => topoTargetList.value.filter((row) => row.enabled))
const selectedTopoTargetCount = computed(() => selectedTopoTargets.value.length)

const maxOccurrenceCount = (checkSeconds: number) => {
  return Math.max(Math.floor(checkSeconds / 60), 1)
}

const updateTopologyNumber = (field: 'Tline' | 'Tsymbolsize', value: number | undefined) => {
  if (value !== undefined && Number.isFinite(value)) {
    formConfig.Topology[field] = String(value)
  }
}

const showValidationIssue = (validationIssue: ConfigValidationIssue) => {
  ElMessage.error(t(validationIssue.key, validationIssue.params ?? {}))
}

const chinaMapVisible = ref(false)
type ChinaMapProviderKey = string

const chinaMapTab = ref<ChinaMapProviderKey>('ctcc')
const currentProvince = ref('')
interface ProvinceEditSession {
  mapping: Config['Chinamap']
  province: string
  providers: Config['Chinamap'][string]
}
const currentProvinceEdit = shallowRef<ProvinceEditSession | null>(null)
const isCurrentProvinceEdit = (session: ProvinceEditSession | null): session is ProvinceEditSession =>
  !isUnmounted && configReady.value && session !== null &&
  formConfig.Chinamap === session.mapping && currentProvince.value === session.province &&
  Object.prototype.hasOwnProperty.call(session.mapping, session.province) &&
  session.mapping[session.province] === session.providers
const chinaMapIps = reactive<Record<string, string>>({
  ctcc: '',
  cucc: '',
  cmcc: ''
})
const lineName = ref('')
const customLines = computed(() => Object.keys(chinaMapIps).filter(key => key.startsWith('line:')))
const addLine = () => {
  const name = lineName.value.trim()
  if (!validLineName(name)) {
    ElMessage.warning(t('common.lineHint'))
    return
  }
  const key = 'line:' + name
  chinaMapIps[key] ??= ''
  chinaMapTab.value = key
  lineName.value = ''
}
const removeLine = (key: string) => {
  if (!key.startsWith('line:')) return
  delete chinaMapIps[key]
  chinaMapTab.value = 'ctcc'
}
const chinaMapValidationIssue = ref<{
  provider: ChinaMapProviderKey
  address: string
} | null>(null)
const chinaMapValidationError = (provider: ChinaMapProviderKey) => {
  const issue = chinaMapValidationIssue.value
  return issue?.provider === provider
    ? t('config.validationMappingAddress', { address: issue.address })
    : ''
}
const clearChinaMapValidation = (provider: ChinaMapProviderKey) => {
  if (chinaMapValidationIssue.value?.provider === provider) {
    chinaMapValidationIssue.value = null
  }
}
const addProvinceVisible = ref(false)
const newProvinceName = ref('')
const newProvinceMapping = shallowRef<Config['Chinamap'] | null>(null)

const closeEditingDialogs = () => {
  activeTemplate.value = -1
  addNodeVisible.value = false
  addProvinceVisible.value = false
  newNodeNetwork.value = null
  newProvinceMapping.value = null
  editNodeVisible.value = false
  pingConfigVisible.value = false
  topoConfigVisible.value = false
  chinaMapVisible.value = false
  currentNodeEdit.value = null
  currentPingNode.value = null
  currentTopoNode.value = null
  currentProvinceEdit.value = null
  pingTargetList.value = []
  topoTargetList.value = []
  currentProvince.value = ''
  chinaMapValidationIssue.value = null
}

const loadConfig = async () => {
  if (isUnmounted || saving.value || importExportBusy.value) {
    return
  }
  const requestId = ++configRequestId
  loadingConfig.value = true
  configError.value = false
  try {
    const cfg = await configStore.loadConfig()
    if (isUnmounted || requestId !== configRequestId) {
      return
    }

    if (!cfg) {
      configError.value = true
      return
    }

    closeEditingDialogs()
    const draft = JSON.parse(JSON.stringify(cfg)) as Config
    // Restore the server's default key order under the optional display ranks.
    if (Object.values(draft.Network).some((node) => node.Order)) {
      draft.Network = Object.fromEntries(Object.keys(draft.Network).sort().map((addr) => [addr, draft.Network[addr]!]))
    }
    discoveredTemplates.value = []
    delete formConfig.ProbeTemplates
    Object.assign(formConfig, createConfigDraft(draft))
    wasSubscriber.value = cloudMode.value && cloudRole.value === 'subscriber'
    managedNode.value = ''
    configLoaded.value = true
    validationAttempted.value = false
    savedSnapshot.value = serializeConfig(formConfig)
  } finally {
    if (!isUnmounted && requestId === configRequestId) {
      loadingConfig.value = false
    }
  }
}

const isRecord = (value: unknown): value is Record<string, unknown> => {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

const normalizeImportedConfig = (value: unknown): Record<string, unknown> | null => {
  if (
    !isRecord(value) ||
    typeof value.Name !== 'string' ||
    typeof value.Addr !== 'string' ||
    !isRecord(value.Base) ||
    Object.values(value.Base).some((item) => typeof item !== 'number' || !Number.isFinite(item)) ||
    !isRecord(value.Topology) ||
    Object.values(value.Topology).some((item) => typeof item !== 'string') ||
    !isRecord(value.Network) ||
    (value.Mode !== undefined &&
      value.Mode !== null &&
      (!isRecord(value.Mode) ||
        Object.values(value.Mode).some((item) => typeof item !== 'string'))) ||
    (value.Chinamap !== undefined && value.Chinamap !== null && !isRecord(value.Chinamap)) ||
    (value.Toollimit !== undefined &&
      (typeof value.Toollimit !== 'number' || !Number.isFinite(value.Toollimit))) ||
    (value.Authiplist !== undefined && typeof value.Authiplist !== 'string')
  ) {
    return null
  }

  const network: Record<string, unknown> = Object.create(null)
  for (const [addr, rawMember] of Object.entries(value.Network)) {
    if (
      !isRecord(rawMember) ||
      (rawMember.Order !== undefined && (typeof rawMember.Order !== 'number' ||
        !Number.isInteger(rawMember.Order) || rawMember.Order < 0 || rawMember.Order > CONFIG_LIMITS.networkNodes)) ||
      typeof rawMember.Name !== 'string' ||
      typeof rawMember.Addr !== 'string' ||
      (rawMember.AlternateAddr !== undefined && typeof rawMember.AlternateAddr !== 'string') ||
      (rawMember.Smartping !== undefined && typeof rawMember.Smartping !== 'boolean') ||
      (rawMember.Ping != null &&
        (!Array.isArray(rawMember.Ping) ||
          rawMember.Ping.some((target) => typeof target !== 'string'))) ||
      (rawMember.Topology != null &&
        (!Array.isArray(rawMember.Topology) ||
          rawMember.Topology.some(
            (rule) =>
              !isRecord(rule) || Object.values(rule).some((item) => typeof item !== 'string')
          )))
    ) {
      return null
    }
    network[addr] = {
      ...rawMember,
      Smartping: rawMember.Smartping ?? false,
      Ping: Array.isArray(rawMember.Ping) ? rawMember.Ping : [],
      Topology: Array.isArray(rawMember.Topology) ? rawMember.Topology : []
    }
  }

  const chinaMap: Record<string, unknown> = Object.create(null)
  if (isRecord(value.Chinamap)) {
    for (const [province, rawProviders] of Object.entries(value.Chinamap)) {
      if (rawProviders != null && !isRecord(rawProviders)) {
        return null
      }
      for (const provider of Object.keys(rawProviders ?? {})) {
        const addresses = rawProviders?.[provider]
        if (provider.startsWith('line:') && addresses == null) return null
        if (
          addresses != null &&
          (!Array.isArray(addresses) || addresses.some((address) => typeof address !== 'string'))
        ) {
          return null
        }
      }
      chinaMap[province] = {
        ...rawProviders,
        ctcc: Array.isArray(rawProviders?.ctcc) ? rawProviders.ctcc : [],
        cucc: Array.isArray(rawProviders?.cucc) ? rawProviders.cucc : [],
        cmcc: Array.isArray(rawProviders?.cmcc) ? rawProviders.cmcc : []
      }
    }
  }

  return {
    ProbeTemplates: value.ProbeTemplates ?? undefined,
    Name: value.Name,
    Addr: value.Addr,
    Base: { ...value.Base },
    Topology: { ...value.Topology },
    Mode: isRecord(value.Mode) ? value.Mode : {},
    Network: network,
    Chinamap: chinaMap,
    Toollimit: typeof value.Toollimit === 'number' ? value.Toollimit : 0,
    Authiplist: typeof value.Authiplist === 'string' ? value.Authiplist : ''
  }
}

async function runCloud(action: 'test' | 'sync') {
  if (!cloudMode.value || isUnmounted || !configReady.value || saving.value ||
      importExportBusy.value || (action === 'sync' && isDirty.value)) return
  if (!password.value) {
    ElMessage.warning(t('common.pleaseEnterPassword'))
    return
  }
  if (action === 'test' && !formConfig.Mode.Endpoint && formConfig.Mode.EndpointConfigured !== 'true') {
    ElMessage.warning(t('config.validationCloudEndpoint'))
    return
  }
  const controller = new AbortController()
  saveAbortController = controller
  cloudBusy.value = true
  const syncing = action === 'sync'
  const failure = syncing ? t('config.syncFailed') : t('config.testFailed')
  try {
    const result = await cloudAction(action, password.value, formConfig.Mode.Endpoint || '',
      controller.signal, formConfig.Mode.Template || '', names => {
        if (!isUnmounted) discoveredTemplates.value = names
      }, cloudRole.value, switchingToManaged.value ? managedNode.value : '')
    if (isUnmounted) return
    if (result === 'success') ElMessage.success(syncing ? t('config.syncSuccess') : t('config.testSuccess'))
    else if (result === 'cloud_identity' && !syncing && discoveredTemplates.value.length) {
      ElMessage.warning(t('config.missingIdentity'))
    }
    else if (result === 'password') ElMessage.error(t('common.passwordError'))
    else if (result === 'busy') ElMessage.warning(t('config.syncBusy'))
    else ElMessage.error(cloudFailure(result, failure))
    if (syncing && !isDirty.value && result !== 'password' && result !== 'busy') {
      cloudBusy.value = false
      await loadConfig()
    }
  } catch (error) {
    if (!isUnmounted && !isRequestCanceled(error)) ElMessage.error(failure)
  } finally {
    if (saveAbortController === controller) saveAbortController = null
    cloudBusy.value = false
    password.value = ''
  }
}

const handleSave = async () => {
  if (isUnmounted || !configReady.value || saving.value || importExportBusy.value) {
    return
  }
  validationAttempted.value = true
  const validationIssue = currentValidationIssue.value
  if (validationIssue) {
    void focusValidationIssue(validationIssue)
    return
  }
  if (!password.value) {
    ElMessage.warning(t('common.pleaseEnterPassword'))
    return
  }

  const controller = new AbortController()
  saveAbortController = controller
  saving.value = true
  const submittedConfig = JSON.parse(JSON.stringify(formConfig)) as Config
  const submittedSnapshot = serializeConfig(submittedConfig)
  // Point at an existing row only in the submitted copy. Failed saves leave
  // the original local row and selection available for retry.
  if (switchingToManaged.value && managedNode.value) submittedConfig.Addr = managedNode.value
  try {
    await configStore.saveConfig(submittedConfig, password.value, controller.signal)
    if (!isUnmounted) {
      if (submittedConfig.Mode.Type === 'cloud' && submittedConfig.Mode.Role && currentSnapshot.value === submittedSnapshot) {
        saving.value = false
        password.value = ''
        await loadConfig()
        if (!isUnmounted && !configError.value) ElMessage.success(t('common.saveSuccess'))
        return
      }
      if (submittedConfig.Mode.Endpoint || submittedConfig.Mode.Type === 'local') {
        const mode = submittedConfig.Mode
        if (mode.Type === 'local') {
          delete mode.Role
          delete mode.Template
          delete mode.KeepLocalPing
          delete mode.KeepLocalOrder
          delete mode.KeepLocalTopology
        }
        if (mode.Endpoint) {
          delete mode.Endpoint
          mode.EndpointConfigured = 'true'
        }
        delete mode.Status
        delete mode.LastError
        delete mode.LastSuccTime
        if (currentSnapshot.value === submittedSnapshot) formConfig.Mode = { ...mode }
      }
      savedSnapshot.value = serializeConfig(submittedConfig)
      validationAttempted.value = false
      ElMessage.success(t('common.saveSuccess'))
    }
  } catch (error: unknown) {
    if (!isUnmounted && !isRequestCanceled(error)) {
      ElMessage.error(cloudFailure(error instanceof Error ? error.message : '', t('common.saveFailed') + ': ' + (error instanceof Error ? error.message : '')))
    }
    if (!isRequestCanceled(error)) {
      console.error('保存失败', error)
    }
  } finally {
    if (saveAbortController === controller) {
      saveAbortController = null
    }
    if (!isUnmounted) {
      password.value = ''
      saving.value = false
    }
  }
}

const handleExport = async () => {
  if (isUnmounted || !configReady.value || importExportBusy.value || saving.value) {
    return
  }
  if (!importExportPassword.value) {
    ElMessage.warning(t('common.pleaseEnterPassword'))
    return
  }

  const controller = new AbortController()
  passwordVerificationAbortController = controller
  exporting.value = true
  let passwordVerified = false
  try {
    const verification = await verifyConfigPassword(importExportPassword.value, controller.signal)
    if (isUnmounted) {
      return
    }
    if (verification === 'rate-limited') {
      ElMessage.error(t('common.tooManyRequests'))
      return
    }
    if (verification !== 'valid') {
      ElMessage.error(t('common.passwordError'))
      return
    }

    passwordVerified = true
    const exportConfig = JSON.parse(JSON.stringify(formConfig)) as Record<string, unknown>
    delete exportConfig.Password
    delete exportConfig.Ver
    if (cloudMode.value || formConfig.Mode.EndpointConfigured || formConfig.Mode.Endpoint) {
      exportConfig.Mode = { Type: 'local' }
    }

    const blob = new Blob([JSON.stringify(exportConfig, null, 2)], { type: 'application/json' })
    const url = URL.createObjectURL(blob)
    try {
      const link = document.createElement('a')
      link.href = url
      link.download = `smartping-config-${new Date().toISOString().slice(0, 10)}.json`
      link.click()
    } finally {
      URL.revokeObjectURL(url)
    }

    ElMessage.success(t('config.configExported'))
  } catch (error) {
    if (!isUnmounted && !isRequestCanceled(error)) {
      ElMessage.error(t(passwordVerified ? 'config.configExportFailed' : 'config.passwordVerifyFailed'))
    }
    if (!isRequestCanceled(error)) {
      console.error(passwordVerified ? '配置导出失败' : '密码验证失败', error)
    }
  } finally {
    if (passwordVerificationAbortController === controller) {
      passwordVerificationAbortController = null
    }
    if (!isUnmounted) {
      importExportPassword.value = ''
      exporting.value = false
    }
  }
}

const handleImportFile = async (file: UploadFile) => {
  if (isUnmounted || !configReady.value || importExportBusy.value || saving.value) {
    return
  }
  if (!file.raw) {
    ElMessage.error(t('config.configInvalid'))
    return
  }
  const rawFile = file.raw
  if (rawFile.size > CONFIG_LIMITS.importFileBytes) {
    ElMessage.error(t('config.configFileTooLarge'))
    return
  }
  if (!importExportPassword.value) {
    ElMessage.warning(t('common.pleaseEnterPassword'))
    return
  }

  const controller = new AbortController()
  passwordVerificationAbortController = controller
  importing.value = true
  try {
    let verification: PasswordVerificationResult
    try {
      verification = await verifyConfigPassword(importExportPassword.value, controller.signal)
    } catch (error) {
      if (!isUnmounted && !isRequestCanceled(error)) {
        ElMessage.error(t('config.passwordVerifyFailed'))
      }
      if (!isRequestCanceled(error)) {
        console.error('密码验证失败', error)
      }
      return
    }

    if (isUnmounted) {
      return
    }
    if (verification === 'rate-limited') {
      ElMessage.error(t('common.tooManyRequests'))
      return
    }
    if (verification !== 'valid') {
      ElMessage.error(t('common.passwordError'))
      return
    }

    try {
      const content = await rawFile.text()
      if (isUnmounted) {
        return
      }
      const importedConfig = normalizeImportedConfig(JSON.parse(content))

      if (!importedConfig) {
        ElMessage.error(t('config.configInvalid'))
        return
      }

      const currentName = formConfig.Name
      const currentAddr = formConfig.Addr
      const currentPort = formConfig.Port

      const candidate = {
        ...JSON.parse(JSON.stringify(formConfig)),
        ...importedConfig,
        Name: currentName,
        Addr: currentAddr,
        Port: currentPort
      } as Config
      if (!candidate.Network[currentAddr] && isValidNodeIP(currentAddr)) {
        const key = nodeIPKey(currentAddr)
        const match = Object.values(candidate.Network).find(node =>
          isValidNodeIP(node.AlternateAddr) && nodeIPKey(node.AlternateAddr) === key)
        if (match) candidate.Addr = match.Addr
      }
      const validationIssue = validateConfigForEdit(candidate)
      if (validationIssue) {
        showValidationIssue(validationIssue)
        return
      }

      closeEditingDialogs()
      Object.assign(formConfig, createConfigDraft(candidate))
      validationAttempted.value = false

      ElMessage.success(t('config.configImported'))
    } catch (error) {
      if (isUnmounted || isRequestCanceled(error)) {
        return
      }
      ElMessage.error(t('config.configParseFailed'))
      console.error('配置文件解析失败', error)
    }
  } finally {
    if (passwordVerificationAbortController === controller) {
      passwordVerificationAbortController = null
    }
    if (!isUnmounted) {
      importExportPassword.value = ''
      importing.value = false
    }
  }
}

const showAddNode = () => {
  if (isUnmounted || !configReady.value) return
  newNodeNetwork.value = formConfig.Network
  newNodeName.value = ''
  newNodeAddr.value = ''
  newAlternate.value = ''
  addNodeVisible.value = true
}

const nodeExists = (address: string, except?: string) => {
  const key = nodeIPKey(address)
  return Object.entries(formConfig.Network).some(([ip, node]) =>
    ip !== except && [ip, node.AlternateAddr].some(value => isValidNodeIP(value) && nodeIPKey(value) === key)
  )
}

const checkAlternate = (addr: string, other: string, except?: string) => {
  if (!other) return true
  if (!validAlternate(addr, other)) {
    ElMessage.warning(t('config.pleaseEnterValidIP'))
    return false
  }
  if (nodeExists(other, except)) {
    ElMessage.warning(t('config.nodeIPExists'))
    return false
  }
  return true
}

const addNode = () => {
  if (isUnmounted || !configReady.value || !addNodeVisible.value ||
    newNodeNetwork.value !== formConfig.Network) return
  if (!newNodeName.value.trim() || !newNodeAddr.value.trim()) {
    ElMessage.warning(t('config.pleaseEnterNodeAndIP'))
    return
  }

  if (!isValidNodeIP(newNodeAddr.value.trim())) {
    ElMessage.warning(t('config.pleaseEnterValidIP'))
    return
  }

  const addr = newNodeAddr.value.trim()
  if (!checkAlternate(addr, newAlternate.value)) return
  if (nodeExists(addr)) {
    ElMessage.warning(t('config.nodeIPExists'))
    return
  }
  if (Object.keys(formConfig.Network).length >= CONFIG_LIMITS.networkNodes) {
    showValidationIssue({ key: 'config.validationNetworkLimit', params: { max: CONFIG_LIMITS.networkNodes } })
    return
  }

  formConfig.Network[addr] = {
    Name: newNodeName.value.trim(),
    ...(newAlternate.value && { AlternateAddr: newAlternate.value }),
    Addr: addr,
    Smartping: false,
    Ping: [],
    Topology: []
  }

  addNodeVisible.value = false
  ElMessage.success(t('config.nodeAdded'))
}

const deleteNode = async (row: NetworkListItem) => {
  if (isUnmounted || !configReady.value) {
    return
  }
  const addr = row.Addr
  const network = formConfig.Network
  const node = network[addr]
  if (!node || node !== row._original || addr === formConfig.Addr) {
    return
  }
  try {
    await ElMessageBox.confirm(
      t('config.deleteNodeConfirm', { name: displayName(row.Name) }),
      t('config.deleteNode'),
      {
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
        type: 'warning'
      }
    )
  } catch {
    return
  }

  // A confirmation belongs to this draft and node, even when an address is
  // reused by a later import, reload or edit while the dialog is pending.
  if (isUnmounted || !configReady.value || formConfig.Network !== network ||
    network[addr] !== node || addr === formConfig.Addr) {
    return
  }
  delete network[addr]
  for (const item of formConfig.ProbeTemplates ?? []) {
    item.Ping = item.Ping.filter(ip => ip !== addr && ip !== node.AlternateAddr)
  }

  for (const member of Object.values(network)) {
    member.Ping = member.Ping.filter((target) => target !== addr && target !== node.AlternateAddr)
    member.Topology = member.Topology.filter((topology) => topology.Addr !== addr)
  }
  ElMessage.success(t('config.nodeDeleted'))
}

const showEditNode = (row: NetworkListItem) => {
  const session = captureNodeEdit(row)
  if (!session) return
  currentNodeEdit.value = session
  editNodeName.value = row.Name
  editNodeAddr.value = row.Addr
  editAlternate.value = session.node.AlternateAddr || ''
  editNodeVisible.value = true
}

const saveEditNode = () => {
  const session = currentNodeEdit.value
  if (!editNodeVisible.value || !isCurrentNodeEdit(session)) return
  if (!editNodeName.value.trim() || !editNodeAddr.value.trim()) {
    ElMessage.warning(t('config.pleaseEnterNodeAndIP'))
    return
  }

  if (!isValidNodeIP(editNodeAddr.value.trim())) {
    ElMessage.warning(t('config.pleaseEnterValidIP'))
    return
  }

  const oldAddr = session.addr
  const newAddr = editNodeAddr.value.trim()
  const newName = editNodeName.value.trim()

  if (cloudMode.value) {
    if (oldAddr !== formConfig.Addr) return
    formConfig.Name = newName
    editNodeVisible.value = false
    ElMessage.success(t('config.nodeUpdated'))
    return
  }

  if (oldAddr !== newAddr && nodeExists(newAddr, oldAddr)) {
    ElMessage.warning(t('config.nodeIPExists'))
    return
  }

  const nodeData = formConfig.Network[oldAddr]
  if (!nodeData) {
    return
  }

  const other = editAlternate.value
  if (!checkAlternate(newAddr, other, oldAddr)) return
  const oldOther = nodeData.AlternateAddr
  if (oldOther !== other || oldAddr !== newAddr) {
    for (const member of [...Object.values(formConfig.Network), ...(formConfig.ProbeTemplates ?? [])]) {
      member.Ping = member.Ping.flatMap(ip => {
        if (ip === oldAddr) return [other && oldAddr.includes(':') !== newAddr.includes(':') ? other : newAddr]
        if (ip !== oldOther) return [ip]
        if (!other) return []
        return [oldAddr.includes(':') !== newAddr.includes(':') ? newAddr : other]
      })
    }
  }
  if (other) nodeData.AlternateAddr = other
  else delete nodeData.AlternateAddr
  nodeData.Name = newName
  nodeData.Addr = newAddr

  if (oldAddr !== newAddr) {
    formConfig.Network[newAddr] = nodeData
    delete formConfig.Network[oldAddr]

    for (const [, member] of orderedNodes(formConfig.Network)) {
      for (const topology of member.Topology) {
        if (topology.Addr === oldAddr) {
          topology.Addr = newAddr
          topology.Name = newName
        }
      }
    }

    if (oldAddr === formConfig.Addr) {
      formConfig.Addr = newAddr
      formConfig.Name = newName
    }
  } else {
    for (const [, member] of orderedNodes(formConfig.Network)) {
      for (const topology of member.Topology) {
        if (topology.Addr === oldAddr) {
          topology.Name = newName
        }
      }
    }

    if (oldAddr === formConfig.Addr) {
      formConfig.Name = newName
    }
  }

  editNodeVisible.value = false
  ElMessage.success(t('config.nodeUpdated'))
}

const updateTargetSelection = (targets: { enabled: boolean }[], mode: 'all' | 'invert') => {
  for (const target of targets) {
    target.enabled = mode === 'all' || !target.enabled
  }
}

const editPingConfig = (row: NetworkListItem) => {
  const session = captureNodeEdit(row)
  if (!session) return
  currentPingNode.value = session
  pingTargetQuery.value = ''
  pingFamily.value = ''
  const currentPingTargets = new Set(session.node.Ping)

  pingTargetList.value = orderedNodes(formConfig.Network)
    .filter(([addr]) => !cloudMode.value || cloudRole.value !== 'subscriber' || addr !== formConfig.Addr)
    .flatMap(([addr, network]) => orderedAddresses(addr, network.AlternateAddr)
      .map(ip => ({
        _original: network,
        Name: network.Name,
        Addr: ip,
        enabled: currentPingTargets.has(ip)
      })))

  pingConfigVisible.value = true
}

const savePingConfig = () => {
  const session = currentPingNode.value
  if (!pingConfigVisible.value || !isCurrentNodeEdit(session)) {
    return
  }

  const selected = selectedPingTargets.value
  if (selected.some(({ Addr, _original }) => session.network[_original.Addr] !== _original ||
    (Addr !== _original.Addr && Addr !== _original.AlternateAddr))) {
    pingConfigVisible.value = false
    return
  }
  const remaining = new Set(selected.map((item) => item.Addr))
  const kept: string[] = []
  for (const addr of session.node.Ping) {
    if (remaining.delete(addr)) kept.push(addr)
  }
  session.node.Ping = [...kept, ...remaining]

  pingConfigVisible.value = false
  ElMessage.success(t('config.pingConfigUpdated'))
}

const editTopoConfig = (row: NetworkListItem) => {
  const session = captureNodeEdit(row)
  if (!session) return
  currentTopoNode.value = session
  topoTargetQuery.value = ''
  const currentTopologies = new Map(
    (formConfig.Network[row.Addr]?.Topology || []).map((topology) => [topology.Addr, topology])
  )

  const ruleNumber = (value: string | undefined, fallback: number, min: number, max: number) => {
    const parsed = Number(value)
    return Number.isFinite(parsed) ? Math.min(Math.max(parsed, min), max) : fallback
  }

  topoTargetList.value = orderedNodes(formConfig.Network)
    .filter(([addr]) => addr !== row.Addr)
    .map(([addr, network]) => {
      const current = currentTopologies.get(addr)
      const checkSeconds = ruleNumber(current?.Thdchecksec, 900, 60, 86400)
      return {
        _original: network,
        Name: network.Name,
        Addr: addr,
        enabled: !!current,
        checkSeconds,
        occurrenceCount: Math.min(
          ruleNumber(current?.Thdoccnum, 3, 1, 10000),
          maxOccurrenceCount(checkSeconds)
        ),
        avgDelay: ruleNumber(current?.Thdavgdelay, 200, 1, 60000),
        lossPercent: ruleNumber(current?.Thdloss, 30, 0, 100)
      }
    })

  topoConfigVisible.value = true
}

const saveTopoConfig = () => {
  const session = currentTopoNode.value
  if (!topoConfigVisible.value || !isCurrentNodeEdit(session)) {
    return
  }

  const selected = selectedTopoTargets.value
  if (selected.some((item) => session.network[item.Addr] !== item._original)) {
    topoConfigVisible.value = false
    return
  }
  const currentRules = new Map(session.node.Topology.map((rule) => [rule.Addr, rule]))
  const currentOrder = new Map(session.node.Topology.map((rule, index) => [rule.Addr, index]))
  const selectedTopologies = [...selected]
    .sort((left, right) =>
      (currentOrder.get(left.Addr) ?? Number.MAX_SAFE_INTEGER) -
      (currentOrder.get(right.Addr) ?? Number.MAX_SAFE_INTEGER)
    )
    .map((item) => ({
      ...currentRules.get(item.Addr),
      Name: item._original.Name,
      Addr: item.Addr,
      Thdchecksec: String(item.checkSeconds),
      Thdoccnum: String(Math.min(item.occurrenceCount, maxOccurrenceCount(item.checkSeconds))),
      Thdavgdelay: String(item.avgDelay),
      Thdloss: String(item.lossPercent)
    }))

  session.node.Topology = selectedTopologies

  topoConfigVisible.value = false
  ElMessage.success(t('config.topoConfigUpdated'))
}

const editChinaMap = (province: string) => {
  if (isUnmounted || !configReady.value ||
    !Object.prototype.hasOwnProperty.call(formConfig.Chinamap, province)) return
  currentProvinceEdit.value = { mapping: formConfig.Chinamap, province, providers: formConfig.Chinamap[province]! }
  currentProvince.value = province
  chinaMapTab.value = 'ctcc'
  chinaMapValidationIssue.value = null

  const provinceData = formConfig.Chinamap[province]!
  lineName.value = ''
  for (const key of customLines.value) delete chinaMapIps[key]
  for (const [key, ips] of Object.entries(provinceData)) {
    if (key.startsWith('line:')) chinaMapIps[key] = ips.join('\n')
  }
  chinaMapIps.ctcc = (provinceData.ctcc || []).join('\n')
  chinaMapIps.cucc = (provinceData.cucc || []).join('\n')
  chinaMapIps.cmcc = (provinceData.cmcc || []).join('\n')

  chinaMapVisible.value = true
}

const saveChinaMap = () => {
  const session = currentProvinceEdit.value
  if (!chinaMapVisible.value || !isCurrentProvinceEdit(session)) {
    return
  }

  const parseIps = (text: string) => {
    return text
      .split('\n')
      .map((ip) => ip.trim())
      .filter((ip) => ip.length > 0)
  }

  const providers: Config['Chinamap'][string] = {
    ...Object.fromEntries(customLines.value.map(key => [key, parseIps(chinaMapIps[key]!)])),
    ctcc: parseIps(chinaMapIps.ctcc!),
    cucc: parseIps(chinaMapIps.cucc!),
    cmcc: parseIps(chinaMapIps.cmcc!)
  }
  for (const [provider, addresses] of Object.entries(providers) as Array<
    [ChinaMapProviderKey, string[]]
  >) {
    const invalidAddress = addresses.find((address) => !isValidNodeIP(address))
    if (invalidAddress) {
      chinaMapValidationIssue.value = { provider, address: invalidAddress }
      chinaMapTab.value = provider
      return
    }
  }

  const mappingTargetCount = Object.entries(formConfig.Chinamap).reduce(
    (count, [province, currentProviders]) =>
      count +
      Object.values(province === currentProvince.value ? providers : currentProviders).reduce(
        (providerCount, addresses) => providerCount + addresses.length,
        0
      ),
    0
  )
  if (mappingTargetCount > CONFIG_LIMITS.mappingTargets) {
    showValidationIssue({
      key: 'config.validationMappingLimit',
      params: { max: CONFIG_LIMITS.mappingTargets }
    })
    return
  }

  session.mapping[session.province] = providers
  chinaMapValidationIssue.value = null

  chinaMapVisible.value = false
  ElMessage.success(t('config.delayConfigUpdated'))
}

const deleteChinaMap = async () => {
  if (!chinaMapVisible.value || !isCurrentProvinceEdit(currentProvinceEdit.value)) {
    return
  }
  const province = currentProvince.value
  const mapping = formConfig.Chinamap
  if (!Object.prototype.hasOwnProperty.call(mapping, province)) {
    return
  }
  const providers = mapping[province]

  try {
    await ElMessageBox.confirm(
      t('config.deleteProvinceConfirm', { province }),
      t('config.deleteProvince'),
      {
        confirmButtonText: t('common.confirm'),
        cancelButtonText: t('common.cancel'),
        type: 'warning'
      }
    )
  } catch {
    return
  }

  if (isUnmounted || !configReady.value || formConfig.Chinamap !== mapping ||
    !Object.prototype.hasOwnProperty.call(mapping, province) || mapping[province] !== providers) {
    return
  }
  delete mapping[province]
  if (currentProvince.value === province) {
    chinaMapVisible.value = false
  }
  ElMessage.success(t('config.provinceDeleted'))
}

const showAddChinaMap = () => {
  if (isUnmounted || !configReady.value) return
  newProvinceMapping.value = formConfig.Chinamap
  newProvinceName.value = ''
  addProvinceVisible.value = true
}

const addProvince = () => {
  if (isUnmounted || !configReady.value || !addProvinceVisible.value ||
    newProvinceMapping.value !== formConfig.Chinamap) return
  if (!newProvinceName.value.trim()) {
    ElMessage.warning(t('config.pleaseEnterProvinceName'))
    return
  }

  const provinceName = newProvinceName.value.trim()
  if (Object.prototype.hasOwnProperty.call(formConfig.Chinamap, provinceName)) {
    ElMessage.warning(t('config.provinceExists'))
    return
  }

  formConfig.Chinamap[provinceName] = { ctcc: [], cucc: [], cmcc: [] }

  addProvinceVisible.value = false
  ElMessage.success(t('config.provinceAdded'))
}

const confirmDiscardChanges = async (): Promise<boolean> => {
  if (!isDirty.value) {
    return true
  }

  try {
    await ElMessageBox.confirm(t('config.unsavedChangesMessage'), t('config.unsavedChanges'), {
      confirmButtonText: t('config.discardChanges'),
      cancelButtonText: t('common.cancel'),
      type: 'warning'
    })
    return true
  } catch {
    return false
  }
}

const handleBeforeUnload = (event: BeforeUnloadEvent) => {
  if (isUnmounted || (!isDirty.value && !saving.value && !importExportBusy.value)) {
    return
  }
  event.preventDefault()
  event.returnValue = ''
}

onBeforeRouteLeave(async () => {
  if (isUnmounted || saving.value || importExportBusy.value) {
    return false
  }
  const discard = await confirmDiscardChanges()
  return discard && !isUnmounted && !saving.value && !importExportBusy.value
})

onMounted(() => {
  window.addEventListener('beforeunload', handleBeforeUnload)
  loadConfig()
})

onUnmounted(() => {
  isUnmounted = true
  configRequestId++
  saveAbortController?.abort()
  passwordVerificationAbortController?.abort()
  window.removeEventListener('beforeunload', handleBeforeUnload)
})
</script>

<style scoped lang="scss">
.config-view__grid {
  display: grid;
  grid-template-columns: minmax(340px, 0.9fr) minmax(0, 1.5fr);
  gap: 20px;
}

.config-view__load-error {
  min-height: 320px;
}

.config-view__load-error-icon {
  font-size: 30px;
}

.config-view__save-meta,
.config-view__save-state {
  display: inline-flex;
  align-items: center;
}

.config-view__validation {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-top: 12px;
  padding: 10px 12px;
  border-left: 3px solid var(--color-danger);
  background: color-mix(in srgb, var(--color-danger) 8%, transparent);
  color: var(--color-danger);
  font-size: 13px;
  line-height: 1.5;

  .el-icon {
    flex: 0 0 auto;
    margin-top: 2px;
  }
}

.config-view__save-meta {
  gap: 14px;
}

.config-view__save-state {
  gap: 6px;
  color: var(--color-success);
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;

  &.is-dirty {
    color: var(--color-warning);
  }
}

.config-view__rail,
.config-view__main {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.config-view__stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.config-view__form {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.config-view__group {
  padding-top: 4px;

  h3 {
    margin: 0 0 12px;
    font-size: 14px;
    font-weight: 600;
    letter-spacing: -0.01em;
    color: var(--color-text-primary);
  }
}

.config-view__province-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: 14px;
}

.config-view__province {
  width: 100%;
  text-align: left;
  cursor: pointer;
  display: flex;
  flex-direction: column;
  gap: 8px;
  font: inherit;
  color: var(--color-text-primary);

  strong {
    font-size: 16px;
    font-weight: 700;
    letter-spacing: -0.03em;
  }

  span {
    font-size: 13px;
    color: var(--color-text-secondary);
  }
}

.config-view__dialog-tip {
  margin: 0 0 16px;
  color: var(--color-text-secondary);
  line-height: 1.7;
}

.config-view__ip-editor :deep(.el-textarea__inner) {
  font-family: 'JetBrains Mono', 'Cascadia Code', 'SFMono-Regular', Consolas, monospace;
}

.config-view__ip-editor {
  margin-bottom: 0;
}

.config-view__number-input {
  width: 100%;
}

@media (max-width: 1320px) {
  .config-view__grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
.mode-options { display: flex; flex-wrap: wrap; gap: 12px; font-size: 14px; }
.local-preferences {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 8px;
  font-size: 13px;
  min-width: 0;
  margin: 0;
  padding: 0;
  border: 0;
}

.local-preferences input { margin: 0; }
.local-preferences label {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

[inert] { opacity: .65; }
.node-sort { margin-bottom: 12px; font-size: 13px; }
.order-controls {
  display: flex;
  align-items: center;
  span { cursor: grab; padding: 4px 4px 4px 0; }
  select {
    min-width: 0;
    width: 100%;
    padding: 4px 0;
    background: var(--color-bg-secondary);
    color: inherit;
    border: 0;
    cursor: pointer;
  }
}
.node-actions {
  display: flex;
  gap: 5px;
  :deep(.el-button) {
    min-height: 30px;
    padding-inline: 7px;
    margin: 0;
  }
}
</style>

<style scoped>
.probe-template summary { cursor: pointer; overflow-wrap: anywhere; padding: 8px 0; }
.template-targets { display: grid; gap: 8px; max-height: 240px; overflow: auto; margin-top: 12px; }
.template-targets label { cursor: pointer; overflow-wrap: anywhere; }
</style>
