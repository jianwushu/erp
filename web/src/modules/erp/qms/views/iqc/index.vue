<template>
  <div class="qms-iqc-page">
    <el-card shadow="never">
      <el-tabs v-model="activeTab" @tab-change="handleTabChange">
        <!-- ==================== Tab 1: IQC 来料抽样检验单 ==================== -->
        <el-tab-pane :label="t('qms.iqc.tabOrders')" name="orders">
          <div ref="iqcKpiRef" class="kpi-grid mb-12">
            <div class="kpi-card">
              <div class="kpi-label">{{ t('qms.iqc.kpiTotalOrders') }}</div>
              <div class="kpi-value">{{ orderSummary.total }}</div>
              <div class="kpi-sub">{{ t('qms.iqc.kpiPendingSub', { count: orderSummary.pending }) }}</div>
            </div>
            <div class="kpi-card is-success">
              <div class="kpi-label">{{ t('qms.iqc.kpiPassExempt') }}</div>
              <div class="kpi-value text-success">{{ orderSummary.pass }}</div>
              <div class="kpi-sub">{{ t('qms.iqc.kpiExemptSub', { count: orderSummary.exempt }) }}</div>
            </div>
            <div class="kpi-card is-danger">
              <div class="kpi-label">{{ t('qms.iqc.kpiFail') }}</div>
              <div class="kpi-value text-danger">{{ orderSummary.fail }}</div>
              <div class="kpi-sub">{{ t('qms.iqc.kpiFailSub') }}</div>
            </div>
            <div class="kpi-card is-warning">
              <div class="kpi-label">{{ t('qms.iqc.kpiTightened') }}</div>
              <div class="kpi-value text-warning">{{ orderSummary.tightened }}</div>
              <div class="kpi-sub">{{ t('qms.iqc.kpiTightenedSub') }}</div>
            </div>
          </div>

          <el-form :model="orderQuery" inline class="search-form">
            <el-form-item :label="t('qms.iqc.orderNo')">
              <el-input v-model="orderQuery.orderNo" :placeholder="t('qms.iqc.orderNoPlaceholder')" clearable style="width: 155px" @keyup.enter="searchOrders" />
            </el-form-item>
            <el-form-item :label="t('qms.iqc.lotNo')">
              <el-input v-model="orderQuery.lotNo" :placeholder="t('qms.iqc.lotNoPlaceholder')" clearable style="width: 145px" @keyup.enter="searchOrders" />
            </el-form-item>
            <el-form-item :label="t('qms.iqc.supplier')">
              <RemoteSelect
                v-model="orderQuery.supplierId"
                :fetcher="pageIqcSuppliers"
                :label-formatter="formatSupplierOption"
                :placeholder="t('qms.common.all')"
                clearable
                style="width: 175px"
              />
            </el-form-item>
            <el-form-item :label="t('qms.iqc.strictness')">
              <el-select v-model="orderQuery.strictness" :placeholder="t('qms.common.all')" clearable style="width: 115px">
                <el-option v-for="o in STRICTNESS_OPTS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('qms.iqc.result')">
              <el-select v-model="orderQuery.result" :placeholder="t('qms.common.all')" clearable style="width: 125px">
                <el-option :label="t('qms.iqc.resultPending')" value="PENDING" />
                <el-option :label="t('qms.iqc.resultPass')" value="PASS" />
                <el-option :label="t('qms.iqc.resultExemptPass')" value="EXEMPT_PASS" />
                <el-option :label="t('qms.iqc.resultFail')" value="FAIL" />
                <el-option :label="t('qms.iqc.resultConcession')" value="CONCESSION" />
              </el-select>
            </el-form-item>
            <el-form-item>
              <el-button type="primary" @click="searchOrders">{{ t('qms.common.search') }}</el-button>
              <el-button @click="resetOrderQuery">{{ t('qms.common.reset') }}</el-button>
            </el-form-item>
          </el-form>

          <div ref="iqcToolbarRef" class="toolbar-row mb-12">
            <div class="toolbar-left">
              <el-button v-perm="'qms:iqc:add'" type="primary" @click="openCreateOrder">{{ t('qms.iqc.createOrder') }}</el-button>
              <el-button v-perm="'qms:iqc:export'" type="warning" plain @click="handleExportOrders">{{ t('qms.iqc.exportExcel') }}</el-button>
            </div>
            <el-button size="small" :icon="Guide" @click="iqcTour.start()">{{ t('common.pageGuide') }}</el-button>
          </div>

          <el-table v-loading="orderLoading" :data="orders" border stripe>
            <el-table-column :label="t('qms.iqc.orderNo')" prop="orderNo" min-width="175" sortable />
            <el-table-column :label="t('qms.iqc.receiptNo')" prop="receiptNo" min-width="140" sortable show-overflow-tooltip>
              <template #default="{ row }">{{ row.receiptNo || '-' }}</template>
            </el-table-column>
            <el-table-column prop="supplierName" :label="t('qms.iqc.supplier')" min-width="140" sortable show-overflow-tooltip>
              <template #default="{ row }">{{ row.supplierName || '-' }}</template>
            </el-table-column>
            <el-table-column prop="itemCode" :label="t('qms.iqc.item')" min-width="175" sortable show-overflow-tooltip>
              <template #default="{ row }">
                <span class="mono">{{ row.itemCode }}</span> {{ row.itemName }}
              </template>
            </el-table-column>
            <el-table-column :label="t('qms.iqc.incomingLot')" prop="lotNo" min-width="130" sortable />
            <el-table-column prop="lotQty" :label="t('qms.iqc.lotQty')" width="90" align="right" sortable :sort-method="sortNumeric('lotQty')">
              <template #default="{ row }">{{ formatQty(row.lotQty) }}</template>
            </el-table-column>
            <el-table-column prop="strictness" :label="t('qms.iqc.strictness')" width="110" align="center" sortable>
              <template #header>
                <FieldLabel :label="t('qms.iqc.strictness')" :hint="t('qms.iqc.strictnessHint')" />
              </template>
              <template #default="{ row }">
                <el-tag size="small" :type="strictnessTagType(row.strictness)">{{ strictnessText(row.strictness) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="t('qms.iqc.aqlPlan')" min-width="205" align="center">
              <template #header>
                <FieldLabel :label="t('qms.iqc.aqlPlan')" :hint="t('qms.iqc.aqlPlanHint')" />
              </template>
              <template #default="{ row }">
                <span v-if="row.strictness === 'EXEMPT'" class="text-success">{{ t('qms.iqc.exemptZero') }}</span>
                <span v-else class="mono">
                  {{
                    t('qms.iqc.aqlPlanDetail', {
                      level: row.inspectionLevel,
                      aql: row.aqlValue,
                      letter: row.sampleCodeLetter,
                      n: row.sampleSize,
                      ac: row.acQty,
                      re: row.reQty,
                    })
                  }}
                </span>
              </template>
            </el-table-column>
            <el-table-column prop="inspectedQty" :label="t('qms.iqc.inspectedAndDefect')" width="95" align="center" sortable :sort-method="sortNumeric('inspectedQty')">
              <template #default="{ row }">
                <span>{{ row.inspectedQty }} / <b :class="row.defectQty > row.acQty ? 'text-danger' : 'text-success'">{{ row.defectQty }}</b></span>
              </template>
            </el-table-column>
            <el-table-column prop="result" :label="t('qms.iqc.inspectionResult')" width="115" align="center" sortable>
              <template #header>
                <FieldLabel :label="t('qms.iqc.inspectionResult')" :hint="t('qms.iqc.inspectionResultHint')" />
              </template>
              <template #default="{ row }">
                <el-tag size="small" :type="resultTagType(row.result)">{{ resultText(row.result) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="t('qms.iqc.switchingLog')" prop="switchingLog" min-width="210" show-overflow-tooltip />
            <el-table-column :label="t('qms.common.actions')" width="170" align="center" fixed="right">
              <template #default="{ row }">
                <el-button
                  v-if="row.status !== 'COMPLETED'"
                  v-perm="'qms:iqc:inspect'"
                  link
                  type="primary"
                  @click="openInspectDialog(row)"
                >{{ t('qms.iqc.enterInspection') }}</el-button>
                <el-button v-else link type="info" @click="openInspectDialog(row, true)">{{ t('qms.iqc.viewDetail') }}</el-button>
                <el-button v-perm="'qms:iqc:remove'" link type="danger" @click="handleDeleteOrder(row)">{{ t('qms.common.delete') }}</el-button>
              </template>
            </el-table-column>
          </el-table>

          <div class="pagination-bar">
            <el-pagination
              v-model:current-page="orderPage.page"
              v-model:page-size="orderPage.pageSize"
              :page-sizes="[10, 20, 50, 100]"
              :total="orderTotal"
              layout="total, sizes, prev, pager, next"
              @current-change="loadOrders"
              @size-change="searchOrders"
            />
          </div>
        </el-tab-pane>

        <!-- ==================== Tab 2: GB/T 2828.1 AQL 抽样表与计算器 ==================== -->
        <el-tab-pane :label="t('qms.iqc.tabAql')" name="aql">
          <div class="aql-calc-panel mb-16">
            <div class="panel-title">{{ t('qms.iqc.calcTitle') }}</div>
            <el-form :model="calcForm" inline>
              <el-form-item :label="t('qms.iqc.incomingLotQty')">
                <el-input-number v-model="calcForm.lotQty" :min="1" :max="10000000" style="width: 150px" />
              </el-form-item>
              <el-form-item :label="t('qms.iqc.inspectionLevel')">
                <el-select v-model="calcForm.inspectionLevel" style="width: 110px">
                  <el-option v-for="l in LEVEL_OPTS" :key="l" :label="l" :value="l" />
                </el-select>
              </el-form-item>
              <el-form-item :label="t('qms.iqc.aqlLimit')">
                <el-select v-model="calcForm.aqlValue" style="width: 110px">
                  <el-option v-for="v in AQL_OPTS" :key="v" :label="v" :value="v" />
                </el-select>
              </el-form-item>
              <el-form-item :label="t('qms.iqc.switchingStrictness')">
                <el-select v-model="calcForm.strictness" style="width: 120px">
                  <el-option v-for="o in STRICTNESS_OPTS" :key="o.value" :label="o.label" :value="o.value" />
                </el-select>
              </el-form-item>
              <el-form-item>
                <el-button type="primary" @click="runAqlCalc">{{ t('qms.iqc.generatePlan') }}</el-button>
              </el-form-item>
            </el-form>

            <div v-if="calcResult" class="calc-result-banner">
              <div class="calc-badges">
                <el-tag type="primary" effect="dark">{{ t('qms.iqc.codeLetterTag', { letter: calcResult.effectiveLetter }) }}</el-tag>
                <el-tag type="info" effect="dark">{{ t('qms.iqc.sampleSizeTag', { n: calcResult.sampleSize }) }}</el-tag>
                <el-tag type="success" effect="dark">{{ t('qms.iqc.acTag', { ac: calcResult.acQty }) }}</el-tag>
                <el-tag type="danger" effect="dark">{{ t('qms.iqc.reTag', { re: calcResult.reQty }) }}</el-tag>
              </div>
              <div class="calc-explain">{{ calcResult.explanation }}</div>
            </div>
          </div>

          <div class="toolbar-row mb-12">
            <el-radio-group v-model="refTableType" size="small">
              <el-radio-button value="normal">{{ t('qms.iqc.tableNormal') }}</el-radio-button>
              <el-radio-button value="tightened">{{ t('qms.iqc.tableTightened') }}</el-radio-button>
              <el-radio-button value="reduced">{{ t('qms.iqc.tableReduced') }}</el-radio-button>
              <el-radio-button value="letters">{{ t('qms.iqc.tableLetters') }}</el-radio-button>
            </el-radio-group>
          </div>

          <el-table v-if="refTableType === 'letters'" :data="aqlTables.lotRanges || []" border stripe size="small">
            <el-table-column :label="t('qms.iqc.lotRange')" prop="label" width="160" />
            <el-table-column v-for="lv in LEVEL_OPTS" :key="lv" :label="lv" align="center">
              <template #default="{ row }">{{ row.levels?.[lv] }}</template>
            </el-table-column>
          </el-table>

          <el-table v-else :data="activeRefRows" border stripe size="small">
            <el-table-column :label="t('qms.iqc.codeLetter')" prop="letter" width="70" align="center" fixed />
            <el-table-column :label="t('qms.iqc.sampleSizeN')" prop="sampleSize" width="90" align="center" fixed />
            <el-table-column v-for="v in AQL_OPTS" :key="v" :label="`AQL ${v}`" align="center" min-width="82">
              <template #default="{ row }">
                <span :class="row[v] === '↓' || row[v] === '↑' ? 'text-muted' : 'mono'">{{ row[v] }}</span>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <!-- ==================== Tab 3: 免检 / 加严转移策略台账 ==================== -->
        <el-tab-pane :label="t('qms.iqc.tabRules')" name="rules">
          <div class="toolbar-row mb-12">
            <div class="toolbar-left">
              <el-button v-perm="'qms:iqc_rule:save'" type="primary" @click="openRuleDialog()">{{ t('qms.iqc.addRule') }}</el-button>
              <el-button @click="loadRules">{{ t('qms.common.refresh') }}</el-button>
              <el-popover placement="bottom-start" :width="420" trigger="click">
                <template #reference>
                  <el-button link type="info">{{ t('qms.iqc.switchingRulesHelp') }}</el-button>
                </template>
                <div class="text-xs leading-relaxed text-gray-600">
                  <div>{{ t('qms.iqc.ruleHelp1') }}</div>
                  <div>{{ t('qms.iqc.ruleHelp2') }}</div>
                  <div>{{ t('qms.iqc.ruleHelp3') }}</div>
                  <div>{{ t('qms.iqc.ruleHelp4') }}</div>
                  <div>{{ t('qms.iqc.ruleHelp5') }}</div>
                </div>
              </el-popover>
            </div>
          </div>

          <el-table v-loading="ruleLoading" :data="rules" border stripe>
            <el-table-column prop="supplierName" :label="t('qms.iqc.supplier')" min-width="150" sortable show-overflow-tooltip>
              <template #default="{ row }">{{ row.supplierName || t('qms.iqc.allSuppliers') }}</template>
            </el-table-column>
            <el-table-column prop="itemCode" :label="t('qms.iqc.item')" min-width="180" sortable show-overflow-tooltip>
              <template #default="{ row }">
                <span class="mono">{{ row.itemCode }}</span> {{ row.itemName }}
              </template>
            </el-table-column>
            <el-table-column prop="inspectionLevel" :label="t('qms.iqc.levelAql')" width="120" align="center" sortable>
              <template #default="{ row }">{{ row.inspectionLevel }} / {{ row.aqlValue }}</template>
            </el-table-column>
            <el-table-column prop="currentStage" :label="t('qms.iqc.currentStage')" width="120" align="center" sortable>
              <template #default="{ row }">
                <DictTag code="qms_iqc_strictness" :value="row.currentStage" />
              </template>
            </el-table-column>
            <el-table-column prop="consecutivePass" :label="t('qms.iqc.consecutiveStats')" width="160" align="center" sortable>
              <template #default="{ row }">
                <span class="text-success">{{ t('qms.iqc.lotUnit', { count: row.consecutivePass }) }}</span> /
                <span :class="row.stopReceivingAlert ? 'text-danger' : 'text-warning'">{{ t('qms.iqc.lotUnit', { count: row.consecutiveFail }) }}</span>
                <el-tag v-if="row.stopReceivingAlert" type="danger" size="small" style="margin-left: 4px">{{ t('qms.iqc.stopReceivingAlert') }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="t('qms.iqc.recent5Trend')" width="180" align="center">
              <template #default="{ row }">
                <span v-if="!row.recentResults?.length" class="text-muted">{{ t('qms.iqc.noHistory') }}</span>
                <el-tag
                  v-for="(r, idx) in row.recentResults"
                  :key="idx"
                  :type="r === 'PASS' ? 'success' : 'danger'"
                  size="small"
                  style="margin: 0 2px"
                >{{ r === 'PASS' ? t('qms.iqc.shortPass') : t('qms.iqc.shortFail') }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="exemptEnabled" :label="t('qms.iqc.autoExemptPolicy')" width="145" align="center" sortable>
              <template #default="{ row }">
                <el-tag v-if="row.exemptEnabled === 'Y'" type="success" size="small">{{ t('qms.iqc.exemptEnabledTag', { count: row.exemptThreshold }) }}</el-tag>
                <el-tag v-else type="info" size="small">{{ t('qms.iqc.exemptDisabledTag') }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="t('qms.common.actions')" width="140" align="center" fixed="right">
              <template #default="{ row }">
                <el-button v-perm="'qms:iqc_rule:save'" link type="primary" @click="openRuleDialog(row)">{{ t('qms.iqc.configRule') }}</el-button>
                <el-button v-perm="'qms:iqc_rule:remove'" link type="danger" @click="handleDeleteRule(row)">{{ t('qms.common.delete') }}</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>
    </el-card>

    <!-- 新建 IQC 检验单弹窗 -->
    <el-dialog v-model="createVisible" :title="t('qms.iqc.createOrderTitle')" width="700px" destroy-on-close>
      <el-form :model="createForm" label-width="115px">
        <el-form-item :label="t('qms.iqc.linkedPurReceipt')">
          <el-select
            v-model="createForm.receiptId"
            :placeholder="t('qms.iqc.linkedPurReceiptPlaceholder')"
            clearable
            filterable
            style="width: 100%"
            @change="onSelectReceipt"
          >
            <el-option v-for="r in receipts" :key="r.id" :label="`${r.billNo} (${r.supplierName || t('qms.iqc.noSupplier')})`" :value="r.id" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="receiptLines.length > 1" :label="t('qms.iqc.receiptLines')" required>
          <el-select v-model="selectedReceiptLineId" :placeholder="t('qms.iqc.receiptLinesPlaceholder')" filterable style="width: 100%" @change="onSelectReceiptLine">
            <el-option
              v-for="line in receiptLines"
              :key="line.id"
              :label="t('qms.iqc.receiptLineOption', { tag: line.needInspect ? t('qms.iqc.pendingInspectTag') : '', itemCode: line.itemCode, itemName: line.itemName, batchNo: line.batchNo || t('qms.iqc.unfilled'), qty: formatQty(line.qty) })"
              :value="line.id"
            />
          </el-select>
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item :label="t('qms.iqc.supplier')">
              <RemoteSelect
                v-model="createForm.supplierId"
                :fetcher="pageIqcSuppliers"
                :label-formatter="formatSupplierOption"
                :fallback-option="createSupplierFallback"
                :placeholder="t('qms.iqc.selectSupplier')"
                clearable
                :disabled="!!createForm.receiptId"
              />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="t('qms.iqc.item')" required>
              <RemoteSelect
                v-model="createForm.itemId"
                :fetcher="pageIqcItems"
                :label-formatter="formatItemOption"
                :fallback-option="createItemFallback"
                :placeholder="t('qms.iqc.selectItem')"
                :disabled="!!createForm.receiptId"
              />
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item :label="t('qms.iqc.incomingLotNo')">
              <el-input v-model="createForm.lotNo" :placeholder="t('qms.iqc.lotNoAutoPlaceholder')" :disabled="!!createForm.receiptId" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="t('qms.iqc.incomingLotQty')" required>
              <el-input-number v-model="createForm.lotQty" :min="1" :max="10000000" style="width: 100%" :disabled="!!createForm.receiptId" @change="previewCreateAql" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="8">
            <el-form-item :label="t('qms.iqc.inspectionLevel')">
              <el-select v-model="createForm.inspectionLevel" style="width: 100%" @change="previewCreateAql">
                <el-option v-for="l in LEVEL_OPTS" :key="l" :label="l" :value="l" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="AQL">
              <el-select v-model="createForm.aqlValue" style="width: 100%" @change="previewCreateAql">
                <el-option v-for="v in AQL_OPTS" :key="v" :label="v" :value="v" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item :label="t('qms.iqc.strictness')">
              <el-select v-model="createForm.strictness" :placeholder="t('qms.iqc.strictnessAutoPlaceholder')" clearable style="width: 100%" @change="previewCreateAql">
                <el-option v-for="o in STRICTNESS_OPTS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>

        <div v-if="createPreview" class="calc-result-banner mb-12">
          <div class="calc-badges">
            <el-tag type="primary">{{ t('qms.iqc.previewCodeLetter', { letter: createPreview.effectiveLetter }) }}</el-tag>
            <el-tag type="info">{{ t('qms.iqc.previewSampleSize', { n: createPreview.sampleSize }) }}</el-tag>
            <el-tag type="success">Ac = {{ createPreview.acQty }}</el-tag>
            <el-tag type="danger">Re = {{ createPreview.reQty }}</el-tag>
          </div>
          <div class="calc-explain">{{ createPreview.explanation }}</div>
        </div>

        <el-form-item :label="t('qms.common.remark')">
          <el-input v-model="createForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">{{ t('qms.common.cancel') }}</el-button>
        <el-button type="primary" :loading="submitting" @click="submitCreateOrder">{{ t('qms.iqc.submitCreateOrder') }}</el-button>
      </template>
    </el-dialog>

    <!-- 录入 IQC 检验结果弹窗 -->
    <el-dialog v-model="inspectVisible" :title="inspectReadonly ? t('qms.iqc.inspectDetailTitle') : t('qms.iqc.inspectRecordTitle')" width="min(1400px, 95vw)" destroy-on-close>
      <el-descriptions v-if="currentOrder" :column="3" border size="small" class="mb-12">
        <el-descriptions-item :label="t('qms.iqc.orderNo')">{{ currentOrder.orderNo }}</el-descriptions-item>
        <el-descriptions-item :label="t('qms.iqc.item')">{{ currentOrder.itemCode }} {{ currentOrder.itemName }}</el-descriptions-item>
        <el-descriptions-item :label="t('qms.iqc.lotAndQty')">{{ currentOrder.lotNo }} / {{ formatQty(currentOrder.lotQty) }}</el-descriptions-item>
        <el-descriptions-item :label="t('qms.iqc.strictness')">{{ strictnessText(currentOrder.strictness) }}</el-descriptions-item>
        <el-descriptions-item :label="t('qms.iqc.aqlScheme')">{{ t('qms.iqc.aqlSchemeValue', { level: currentOrder.inspectionLevel, aql: currentOrder.aqlValue, letter: currentOrder.sampleCodeLetter }) }}</el-descriptions-item>
        <el-descriptions-item :label="t('qms.iqc.samplingCriteria')">n={{ currentOrder.sampleSize }}, Ac={{ currentOrder.acQty }}, Re={{ currentOrder.reQty }}</el-descriptions-item>
      </el-descriptions>

      <el-form :model="inspectForm" label-width="95px" :disabled="inspectReadonly || !!resultsExcelBusy">
        <el-row :gutter="12">
          <el-col :span="8">
            <el-form-item :label="t('qms.iqc.inspectedQty')">
              <el-input-number v-model="inspectForm.inspectedQty" :min="0" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item :label="t('qms.iqc.defectQty')">
              <el-input-number :model-value="inspectReadonly ? inspectForm.defectQty : calculatedDefectQty" disabled style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item :label="t('qms.iqc.judgeMode')">
              <el-select v-model="inspectForm.result" style="width: 100%">
                <el-option :label="t('qms.iqc.judgeAuto')" value="AUTO" />
                <el-option :label="t('qms.iqc.judgePass')" value="PASS" />
                <el-option :label="t('qms.iqc.judgeFail')" value="FAIL" />
                <el-option :label="t('qms.iqc.judgeConcession')" value="CONCESSION" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>

        <div class="toolbar-row mb-8">
          <div class="toolbar-left">
            <span style="font-weight: 600">{{ t('qms.iqc.itemDetailsTitle') }}</span>
            <el-switch
              v-if="!inspectReadonly || inspectForm.recordSerialNos"
              v-model="inspectForm.recordSerialNos"
              :disabled="inspectReadonly || !!resultsExcelBusy"
              size="small"
              :active-text="t('qms.iqc.recordSerialNos')"
            />
          </div>
          <div v-if="!inspectReadonly">
            <el-button size="small" :loading="resultsExcelBusy === 'download'" :disabled="submitting || !!resultsExcelBusy" @click="handleDownloadResultsTemplate">{{ t('qms.iqc.downloadResultsTpl') }}</el-button>
            <el-button size="small" :loading="resultsExcelBusy === 'import'" :disabled="submitting || !!resultsExcelBusy" @click="resultsExcelInput?.click()">{{ t('qms.iqc.importExcel') }}</el-button>
            <input ref="resultsExcelInput" type="file" accept=".xlsx" hidden @change="handleImportResults" />
            <el-button size="small" type="primary" plain :disabled="!!resultsExcelBusy" @click="addDefectRow">{{ t('qms.iqc.addInspectItem') }}</el-button>
          </div>
        </div>
        <div v-if="!inspectReadonly" class="text-muted mb-12">
          {{ t('qms.iqc.resultsTplHint', { serialHint: inspectForm.recordSerialNos ? t('qms.iqc.resultsTplSerialHint') : '' }) }}
        </div>
        <el-table :data="inspectForm.defectDetails" border size="small" class="mb-12">
          <el-table-column :label="t('qms.iqc.category')" prop="category" width="82" fixed="left" />
          <el-table-column :label="t('qms.iqc.inspectItem')" prop="itemName" width="120" fixed="left" show-overflow-tooltip>
            <template #default="{ row }">
              <el-input v-if="!inspectReadonly && !row.standard" v-model="row.itemName" size="small" :placeholder="t('qms.iqc.inspectItem')" />
              <span v-else>{{ row.itemName }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('qms.iqc.lowerLimit')" prop="lowerLimit" width="76" align="center">
            <template #default="{ row }">{{ row.lowerLimit || '-' }}</template>
          </el-table-column>
          <el-table-column :label="t('qms.iqc.upperLimit')" prop="upperLimit" width="76" align="center">
            <template #default="{ row }">{{ row.upperLimit || '-' }}</template>
          </el-table-column>
          <el-table-column :label="t('qms.iqc.fixedValue')" prop="fixedValue" width="80" align="center">
            <template #default="{ row }">{{ row.fixedValue || '-' }}</template>
          </el-table-column>
          <el-table-column
            v-for="sampleIndex in measurementIndexes"
            :key="sampleIndex"
            :min-width="inspectForm.recordSerialNos ? 115 : 78"
          >
            <template #header>
              <div class="sample-col-header">
                <span>{{ sampleIndex }}#</span>
                <template v-if="inspectForm.recordSerialNos">
                  <el-input
                    v-if="!inspectReadonly"
                    :model-value="inspectForm.sampleSerialNos[sampleIndex - 1] ?? ''"
                    size="small"
                    :placeholder="t('qms.iqc.serialNoPlaceholder')"
                    clearable
                    class="sample-sn-input"
                    @click.stop
                    @update:model-value="(value: string) => updateSampleSerialNo(sampleIndex - 1, value)"
                  />
                  <span v-else class="sample-sn-text mono" :title="inspectForm.sampleSerialNos[sampleIndex - 1] || ''">
                    {{ inspectForm.sampleSerialNos[sampleIndex - 1] || '-' }}
                  </span>
                </template>
              </div>
            </template>
            <template #default="{ row }">
              <el-input
                :model-value="row.measuredValues?.[sampleIndex - 1] ?? ''"
                size="small"
                :placeholder="t('qms.iqc.measuredPlaceholder', { index: sampleIndex })"
                @update:model-value="(value: string) => updateMeasuredValue(row, sampleIndex - 1, value)"
              />
            </template>
          </el-table-column>
          <el-table-column :label="t('qms.iqc.checkResult')" width="84" align="center" fixed="right">
            <template #default="{ row }">
              <el-tag :type="detailResult(row) === 'PASS' ? 'success' : detailResult(row) === 'FAIL' ? 'danger' : 'info'" size="small">
                {{ detailResult(row) === 'PASS' ? t('qms.iqc.checkPass') : detailResult(row) === 'FAIL' ? t('qms.iqc.checkFail') : t('qms.iqc.checkPending') }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column v-if="!inspectReadonly" label="" width="54" align="center" fixed="right">
            <template #default="{ $index }">
              <el-button link type="danger" @click="inspectForm.defectDetails.splice($index, 1)">{{ t('qms.common.delete') }}</el-button>
            </template>
          </el-table-column>
        </el-table>

        <el-form-item :label="t('qms.iqc.inspectRemark')">
          <el-input v-model="inspectForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>

      <el-alert v-if="currentOrder?.switchingLog" type="info" :closable="false" :title="t('qms.iqc.switchingLogPrefix', { log: currentOrder.switchingLog })" />

      <template #footer>
        <el-button @click="inspectVisible = false">{{ t('qms.common.close') }}</el-button>
        <el-button v-if="!inspectReadonly" type="primary" :loading="submitting" :disabled="!!resultsExcelBusy" @click="submitInspect">{{ t('qms.iqc.submitInspectBtn') }}</el-button>
      </template>
    </el-dialog>

    <!-- 转移策略配置弹窗 -->
    <el-dialog v-model="ruleVisible" :title="t('qms.iqc.ruleDialogTitle')" width="560px" destroy-on-close>
      <el-form :model="ruleForm" label-width="125px">
        <el-form-item :label="t('qms.iqc.supplier')">
          <RemoteSelect
            v-model="ruleForm.supplierId"
            :fetcher="pageIqcSuppliers"
            :label-formatter="formatSupplierOption"
            :fallback-option="ruleSupplierFallback"
            :placeholder="t('qms.iqc.supplierAllPlaceholder')"
            clearable
          />
        </el-form-item>
        <el-form-item :label="t('qms.iqc.item')" required>
          <RemoteSelect
            v-model="ruleForm.itemId"
            :fetcher="pageIqcItems"
            :label-formatter="formatItemOption"
            :fallback-option="ruleItemFallback"
            :placeholder="t('qms.iqc.selectItem')"
          />
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item :label="t('qms.iqc.defaultLevel')">
              <el-select v-model="ruleForm.inspectionLevel" style="width: 100%">
                <el-option v-for="l in LEVEL_OPTS" :key="l" :label="l" :value="l" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="t('qms.iqc.defaultAql')">
              <el-select v-model="ruleForm.aqlValue" style="width: 100%">
                <el-option v-for="v in AQL_OPTS" :key="v" :label="v" :value="v" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item :label="t('qms.iqc.currentStage')">
          <el-select v-model="ruleForm.currentStage" style="width: 100%">
            <el-option v-for="o in STRICTNESS_OPTS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('qms.iqc.enableAutoExempt')">
          <el-switch v-model="ruleForm.exemptEnabled" active-value="Y" inactive-value="N" :active-text="t('qms.common.enable')" :inactive-text="t('qms.common.disable')" />
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item :label="t('qms.iqc.exemptThreshold')">
              <el-input-number v-model="ruleForm.exemptThreshold" :min="3" :max="50" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item :label="t('qms.iqc.tightenedRejectLimit')">
              <el-input-number v-model="ruleForm.tightenedRejectLimit" :min="2" :max="20" style="width: 100%" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item :label="t('qms.common.remark')">
          <el-input v-model="ruleForm.remark" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="ruleVisible = false">{{ t('qms.common.cancel') }}</el-button>
        <el-button type="primary" :loading="submitting" @click="submitRule">{{ t('qms.iqc.saveRule') }}</el-button>
      </template>
    </el-dialog>

    <PageTour
      v-model="iqcTour.open.value"
      :steps="iqcTour.resolvedSteps.value"
      @finish="iqcTour.handleFinish"
      @close="iqcTour.handleClose"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Guide } from '@element-plus/icons-vue'
import { DictTag } from '@/kernel'
import { FieldLabel, PageTour, RemoteSelect, sortNumeric, usePageTour, type RemoteSelectFallback } from '@/erp-kit'
import {
  calcAqlPlan,
  createIqcOrder,
  deleteIqcOrder,
  deleteIqcRule,
  downloadIqcResultsTemplate,
  exportIqcOrders,
  getAqlTables,
  getIqcOptions,
  getIqcReceiptOption,
  getIqcTemplateForOrder,
  importIqcResults,
  listIqcOrders,
  listIqcRules,
  pageIqcItems,
  pageIqcSuppliers,
  saveIqcRule,
  submitIqcInspection,
  type IqcItemOption,
  type IqcReceiptLineOption,
  type IqcReceiptOption,
  type IqcResultsExcelSpec,
  type IqcSupplierOption,
} from '@/modules/erp/qms/api'

const { t } = useI18n()

const iqcKpiRef = ref<HTMLElement | null>(null)
const iqcToolbarRef = ref<HTMLElement | null>(null)

const iqcTour = usePageTour({
  key: 'erp.qms.iqc',
  version: 1,
  autoStart: false,
  steps: () => [
    {
      target: () => iqcKpiRef.value,
      title: t('qms.iqc.tourKpiTitle'),
      description: t('qms.iqc.tourKpiDesc'),
      placement: 'bottom',
    },
    {
      target: () => iqcToolbarRef.value,
      title: t('qms.iqc.tourToolbarTitle'),
      description: t('qms.iqc.tourToolbarDesc'),
      placement: 'bottom-start',
    },
    {
      title: t('qms.iqc.tourFlowTitle'),
      description: t('qms.iqc.tourFlowDesc'),
    },
  ],
})

const activeTab = ref('orders')
const LEVEL_OPTS = ['S1', 'S2', 'S3', 'S4', 'GI', 'GII', 'GIII']
const AQL_OPTS = ['0.065', '0.10', '0.15', '0.25', '0.40', '0.65', '1.0', '1.5', '2.5', '4.0', '6.5']
const STRICTNESS_OPTS = computed(() => [
  { label: t('qms.iqc.strictnessNormal'), value: 'NORMAL' },
  { label: t('qms.iqc.strictnessTightened'), value: 'TIGHTENED' },
  { label: t('qms.iqc.strictnessReduced'), value: 'REDUCED' },
  { label: t('qms.iqc.strictnessExempt'), value: 'EXEMPT' },
])

const receipts = ref<IqcReceiptOption[]>([])
const receiptLines = ref<IqcReceiptLineOption[]>([])
const selectedReceiptLineId = ref('')
const createSupplierFallback = ref<RemoteSelectFallback | null>(null)
const createItemFallback = ref<RemoteSelectFallback | null>(null)
const ruleSupplierFallback = ref<RemoteSelectFallback | null>(null)
const ruleItemFallback = ref<RemoteSelectFallback | null>(null)

function formatSupplierOption(s: IqcSupplierOption) {
  return `${s.supplierCode} - ${s.supplierName}`
}

function formatItemOption(p: IqcItemOption) {
  return `${p.itemCode} - ${p.itemName}`
}

// Orders
const orderLoading = ref(false)
const orders = ref<any[]>([])
const orderTotal = ref(0)
const orderPage = reactive({ page: 1, pageSize: 10 })
const orderQuery = reactive({ orderNo: '', lotNo: '', supplierId: '', strictness: '', result: '' })

const orderSummary = computed(() => {
  const list = orders.value
  return {
    total: orderTotal.value,
    pending: list.filter((i) => i.status !== 'COMPLETED').length,
    pass: list.filter((i) => i.result === 'PASS' || i.result === 'EXEMPT_PASS').length,
    exempt: list.filter((i) => i.result === 'EXEMPT_PASS').length,
    fail: list.filter((i) => i.result === 'FAIL').length,
    tightened: list.filter((i) => i.strictness === 'TIGHTENED').length,
  }
})

// AQL calculator & tables
const calcForm = reactive({ lotQty: 500, inspectionLevel: 'GII', aqlValue: '1.0', strictness: 'NORMAL' })
const calcResult = ref<any>(null)
const aqlTables = ref<Record<string, any>>({})
const refTableType = ref('normal')

const activeRefRows = computed(() => {
  if (refTableType.value === 'tightened') return aqlTables.value.tightenedTable || []
  if (refTableType.value === 'reduced') return aqlTables.value.reducedTable || []
  return aqlTables.value.normalTable || []
})

// Rules
const ruleLoading = ref(false)
const rules = ref<any[]>([])
const ruleVisible = ref(false)
const ruleForm = reactive<any>({
  id: '',
  supplierId: '',
  itemId: '',
  inspectionLevel: 'GII',
  aqlValue: '1.0',
  currentStage: 'NORMAL',
  exemptEnabled: 'N',
  exemptThreshold: 10,
  tightenedRejectLimit: 5,
  remark: '',
})

// Create Order Dialog
const submitting = ref(false)
const createVisible = ref(false)
const createPreview = ref<any>(null)
const createForm = reactive<any>({
  receiptId: '',
  receiptNo: '',
  supplierId: '',
  itemId: '',
  lotNo: '',
  lotQty: 500,
  inspectionLevel: 'GII',
  aqlValue: '1.0',
  strictness: '',
  remark: '',
})

// Inspect Dialog
const inspectVisible = ref(false)
const inspectReadonly = ref(false)
const currentOrder = ref<any>(null)
const resultsExcelInput = ref<HTMLInputElement | null>(null)
const resultsExcelBusy = ref<'' | 'download' | 'import'>('')
const inspectForm = reactive<any>({
  id: '',
  inspectedQty: 0,
  defectQty: 0,
  result: 'AUTO',
  recordSerialNos: false,
  sampleSerialNos: [] as string[],
  defectDetails: [],
  remark: '',
})

function formatQty(v: string | number | null | undefined) {
  if (v === null || v === undefined || v === '') return '-'
  const n = Number(v)
  if (!Number.isFinite(n)) return String(v)
  return Number.isInteger(n) ? String(n) : n.toFixed(4).replace(/\.?0+$/, '')
}

function strictnessText(s: string) {
  return STRICTNESS_OPTS.value.find((i) => i.value === s)?.label || s || '-'
}

function strictnessTagType(s: string): 'info' | 'warning' | 'danger' | 'success' {
  if (s === 'TIGHTENED') return 'danger'
  if (s === 'REDUCED') return 'warning'
  if (s === 'EXEMPT') return 'success'
  return 'info'
}

function resultText(r: string) {
  if (r === 'PASS') return t('qms.iqc.resultPass')
  if (r === 'FAIL') return t('qms.iqc.resultFail')
  if (r === 'PENDING') return t('qms.iqc.resultPending')
  return r || '-'
}

function resultTagType(r: string): 'info' | 'success' | 'danger' {
  if (r === 'PASS') return 'success'
  if (r === 'FAIL') return 'danger'
  return 'info'
}

async function loadReceiptOptions() {
  const res = await getIqcOptions(['receipts'])
  receipts.value = res.receipts || []
}

async function loadOrders() {
  orderLoading.value = true
  try {
    const res = await listIqcOrders({ ...orderQuery, ...orderPage })
    orders.value = res.list || []
    orderTotal.value = res.total || 0
  } finally {
    orderLoading.value = false
  }
}

function searchOrders() {
  orderPage.page = 1
  loadOrders()
}

function resetOrderQuery() {
  Object.assign(orderQuery, { orderNo: '', lotNo: '', supplierId: '', strictness: '', result: '' })
  searchOrders()
}

async function loadRules() {
  ruleLoading.value = true
  try {
    const res = await listIqcRules({ page: 1, pageSize: 200 })
    rules.value = res.list || []
  } finally {
    ruleLoading.value = false
  }
}

async function loadAqlTables() {
  try {
    aqlTables.value = (await getAqlTables()) || {}
    await runAqlCalc()
  } catch {
    // 拦截器已提示
  }
}

async function runAqlCalc() {
  calcResult.value = await calcAqlPlan({ ...calcForm })
}

function handleTabChange(name: any) {
  if (name === 'rules') loadRules()
  if (name === 'aql' && !aqlTables.value.normalTable) loadAqlTables()
}

function openCreateOrder() {
  Object.assign(createForm, {
    receiptId: '',
    receiptNo: '',
    supplierId: '',
    itemId: '',
    lotNo: '',
    lotQty: 500,
    inspectionLevel: 'GII',
    aqlValue: '1.0',
    strictness: '',
    remark: '',
  })
  receiptLines.value = []
  selectedReceiptLineId.value = ''
  createSupplierFallback.value = null
  createItemFallback.value = null
  createPreview.value = null
  createVisible.value = true
  void loadReceiptOptions()
  previewCreateAql()
}

async function onSelectReceipt(receiptId: string) {
  receiptLines.value = []
  selectedReceiptLineId.value = ''
  createSupplierFallback.value = null
  createItemFallback.value = null
  Object.assign(createForm, { receiptNo: '', supplierId: '', itemId: '', lotNo: '', lotQty: 500 })
  if (!receiptId) {
    previewCreateAql()
    return
  }
  const detail = await getIqcReceiptOption(receiptId)
  if (!detail) return
  createForm.receiptNo = detail.billNo
  createForm.supplierId = detail.supplierId || ''
  if (detail.supplierId) {
    const label = detail.supplierCode
      ? `${detail.supplierCode} - ${detail.supplierName || ''}`
      : (detail.supplierName || detail.supplierId)
    createSupplierFallback.value = { value: detail.supplierId, label }
  }
  receiptLines.value = detail.lines || []
  if (receiptLines.value.length === 1) {
    selectedReceiptLineId.value = receiptLines.value[0].id
    onSelectReceiptLine(selectedReceiptLineId.value)
  } else if (receiptLines.value.length > 1) {
    createPreview.value = null
  } else {
    ElMessage.warning(t('qms.iqc.msgReceiptNoLines'))
  }
}

function onSelectReceiptLine(lineId: string) {
  const line = receiptLines.value.find((item) => item.id === lineId)
  if (!line) {
    createItemFallback.value = null
    Object.assign(createForm, { itemId: '', lotNo: '', lotQty: 0 })
    createPreview.value = null
    return
  }
  createForm.itemId = line.itemId
  createItemFallback.value = line.itemId
    ? { value: line.itemId, label: `${line.itemCode} - ${line.itemName}` }
    : null
  createForm.lotNo = line.batchNo || ''
  createForm.lotQty = Number(line.qty ?? 0)
  previewCreateAql()
}

async function previewCreateAql() {
  if (!createForm.lotQty || createForm.lotQty <= 0) return
  try {
    createPreview.value = await calcAqlPlan({
      lotQty: Math.ceil(Number(createForm.lotQty)),
      inspectionLevel: createForm.inspectionLevel || 'GII',
      aqlValue: createForm.aqlValue || '1.0',
      strictness: createForm.strictness || 'NORMAL',
    })
  } catch {
    createPreview.value = null
  }
}

async function submitCreateOrder() {
  if (!createForm.itemId) {
    ElMessage.warning(t('qms.iqc.msgSelectItem'))
    return
  }
  if (!createForm.lotQty || Number(createForm.lotQty) <= 0) {
    ElMessage.warning(t('qms.iqc.msgLotQtyPositive'))
    return
  }
  submitting.value = true
  try {
    await createIqcOrder({
      receiptId: createForm.receiptId || null,
      receiptNo: createForm.receiptNo || '',
      supplierId: createForm.supplierId || null,
      itemId: createForm.itemId,
      lotNo: createForm.lotNo,
      lotQty: String(createForm.lotQty),
      inspectionLevel: createForm.inspectionLevel,
      aqlValue: createForm.aqlValue,
      strictness: createForm.strictness,
      remark: createForm.remark,
    })
    ElMessage.success(t('qms.iqc.msgOrderCreated'))
    createVisible.value = false
    await loadOrders()
  } finally {
    submitting.value = false
  }
}

async function openInspectDialog(row: any, readonly = false) {
  let details = row.defectDetails || []
  if (row.itemCode) {
    const tpl = await getIqcTemplateForOrder(row.itemCode)
    const configuredItems = tpl?.items || []
    if (configuredItems.length) {
      details = configuredItems.map((item: any) => {
        const existing = details.find((d: any) => d.category === item.category && d.itemName === item.itemName)
        const measuredValues = Array.isArray(existing?.measuredValues) && existing.measuredValues.length
          ? [...existing.measuredValues]
          : String(existing?.measured ?? '').trim()
            ? String(existing.measured).split(/\s*,\s*/).filter(Boolean)
            : []
        return {
          ...existing,
          ...item,
          measuredValues,
          defectCount: existing?.defectCount ?? 0,
          result: existing?.result ?? '',
        }
      })
    }
  }
  currentOrder.value = row
  inspectReadonly.value = readonly
  inspectForm.id = row.id
  inspectForm.inspectedQty = row.inspectedQty || row.sampleSize
  inspectForm.defectQty = row.defectQty || 0
  inspectForm.result = readonly ? row.result : 'AUTO'
  const serialNos = Array.isArray(row.sampleSerialNos) ? [...row.sampleSerialNos] : []
  inspectForm.sampleSerialNos = serialNos
  inspectForm.recordSerialNos = serialNos.some((s: string) => String(s ?? '').trim() !== '')
  inspectForm.remark = row.remark || ''
  inspectForm.defectDetails = JSON.parse(JSON.stringify(details))
  inspectVisible.value = true
}

const measurementIndexes = computed(() =>
  Array.from({ length: Math.max(0, Number(inspectForm.inspectedQty) || 0) }, (_, index) => index + 1),
)

function getResultsExcelSpec(): IqcResultsExcelSpec | undefined {
  const sampleCount = Number(inspectForm.inspectedQty)
  if (!Number.isInteger(sampleCount) || sampleCount < 1) {
    ElMessage.warning(t('qms.iqc.msgInspectedQtyInt'))
    return
  }
  if (!inspectForm.defectDetails.length) {
    ElMessage.warning(t('qms.iqc.msgConfirmItemsFirst'))
    return
  }
  return {
    orderNo: currentOrder.value.orderNo,
    sampleCount,
    includeSerialNo: Boolean(inspectForm.recordSerialNos),
    items: inspectForm.defectDetails.map((row: any) => ({
      category: String(row.category ?? ''),
      itemName: String(row.itemName ?? ''),
      lowerLimit: String(row.lowerLimit ?? ''),
      upperLimit: String(row.upperLimit ?? ''),
      fixedValue: String(row.fixedValue ?? ''),
    })),
  }
}

async function handleDownloadResultsTemplate() {
  const spec = getResultsExcelSpec()
  if (!spec) return
  resultsExcelBusy.value = 'download'
  try {
    await downloadIqcResultsTemplate(spec)
  } finally {
    resultsExcelBusy.value = ''
  }
}

async function handleImportResults(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  if (!file.name.toLowerCase().endsWith('.xlsx')) {
    ElMessage.warning(t('qms.iqc.msgSelectXlsx'))
    return
  }
  const spec = getResultsExcelSpec()
  if (!spec) return
  const details = inspectForm.defectDetails

  resultsExcelBusy.value = 'import'
  try {
    const data = await importIqcResults(file, spec)
    if (!inspectVisible.value || inspectReadonly.value || inspectForm.defectDetails !== details) return
    let importedSerialCount = 0
    if (Array.isArray(data?.sampleSerialNos)) {
      data.sampleSerialNos.forEach((sn, sampleIndex) => {
        if (sn === '') return
        updateSampleSerialNo(sampleIndex, sn)
        importedSerialCount++
      })
    }
    let importedCount = 0
    ;(data?.measuredValues || []).forEach((values, rowIndex) => {
      values.forEach((value, sampleIndex) => {
        if (value === '') return
        updateMeasuredValue(details[rowIndex], sampleIndex, value)
        importedCount++
      })
    })
    if (importedSerialCount > 0) {
      ElMessage.success(t('qms.iqc.msgImportWithSerial', { serialCount: importedSerialCount, count: importedCount }))
    } else {
      ElMessage.success(t('qms.iqc.msgImportMeasured', { count: importedCount }))
    }
  } finally {
    resultsExcelBusy.value = ''
  }
}

const calculatedDefectQty = computed(() => {
  const failedSamples = new Set<number>()
  const sampleCount = measurementIndexes.value.length

  for (const row of inspectForm.defectDetails) {
    if (!Array.isArray(row.measuredValues)) continue
    for (let sampleIndex = 0; sampleIndex < Math.min(sampleCount, row.measuredValues.length); sampleIndex++) {
      if (failedSamples.has(sampleIndex)) continue
      const measuredText = String(row.measuredValues[sampleIndex] ?? '').trim()
      if (measuredText && !isDetailValuePass(row, measuredText)) failedSamples.add(sampleIndex)
    }
  }
  return failedSamples.size
})

function updateMeasuredValue(row: any, sampleIndex: number, value: string | number) {
  if (!Array.isArray(row.measuredValues)) row.measuredValues = []
  row.measuredValues[sampleIndex] = String(value ?? '')
}

function updateSampleSerialNo(sampleIndex: number, value: string) {
  if (!Array.isArray(inspectForm.sampleSerialNos)) inspectForm.sampleSerialNos = []
  inspectForm.sampleSerialNos[sampleIndex] = String(value ?? '')
}

function isDetailValuePass(row: any, measuredText: string): boolean {
  const fixedValueText = String(row.fixedValue ?? '').trim()
  if (fixedValueText) {
    const measuredNumber = Number(measuredText)
    const fixedNumber = Number(fixedValueText)
    if (Number.isFinite(measuredNumber) && Number.isFinite(fixedNumber)) {
      return measuredNumber === fixedNumber
    }
    return measuredText === fixedValueText
  }

  const measured = Number(measuredText)
  const lowerLimitText = String(row.lowerLimit ?? '').trim()
  const upperLimitText = String(row.upperLimit ?? '').trim()
  const hasLowerLimit = lowerLimitText !== ''
  const hasUpperLimit = upperLimitText !== ''
  if (!hasLowerLimit && !hasUpperLimit) {
    return true
  }
  const lowerLimit = Number(lowerLimitText)
  const upperLimit = Number(upperLimitText)
  return (
    Number.isFinite(measured)
    && (!hasLowerLimit || (Number.isFinite(lowerLimit) && measured >= lowerLimit))
    && (!hasUpperLimit || (Number.isFinite(upperLimit) && measured <= upperLimit))
  )
}

function summarizeMeasurements(row: any) {
  const sampleCount = measurementIndexes.value.length
  const measuredValues = Array.isArray(row.measuredValues) ? row.measuredValues : []
  let failedCount = 0
  let measuredCount = 0

  for (let sampleIndex = 0; sampleIndex < Math.min(sampleCount, measuredValues.length); sampleIndex++) {
    const measuredText = String(measuredValues[sampleIndex] ?? '').trim()
    if (!measuredText) continue
    measuredCount++
    if (!isDetailValuePass(row, measuredText)) failedCount++
  }

  const result = failedCount > 0 ? 'FAIL' : measuredCount > 0 ? 'PASS' : ''
  return { sampleCount, failedCount, measuredCount, result }
}

function detailResult(row: any) {
  return summarizeMeasurements(row).result
}

function updateDetailResult(row: any) {
  const { failedCount, result } = summarizeMeasurements(row)
  row.defectCount = failedCount
  row.result = result
}

function addDefectRow() {
  inspectForm.defectDetails.push({
    category: '',
    itemName: '',
    lowerLimit: '',
    upperLimit: '',
    fixedValue: '',
    measured: '',
    measuredValues: [],
    defectCount: 0,
    severity: 'MAJOR',
    result: '',
  })
}

async function submitInspect() {
  const sampleCount = Number(inspectForm.inspectedQty) || 0
  if (sampleCount <= 0 && currentOrder.value?.strictness !== 'EXEMPT') {
    ElMessage.warning(t('qms.iqc.msgEnterInspectedQty'))
    return
  }

  let sampleSerialNos: string[] = []
  if (inspectForm.recordSerialNos && sampleCount > 0) {
    const seen = new Set<string>()
    for (let i = 0; i < sampleCount; i++) {
      const sn = String(inspectForm.sampleSerialNos?.[i] ?? '').trim()
      if (!sn) {
        ElMessage.warning(t('qms.iqc.msgEnterSampleSn', { index: i + 1 }))
        return
      }
      if (seen.has(sn)) {
        ElMessage.warning(t('qms.iqc.msgDuplicateSn', { sn }))
        return
      }
      seen.add(sn)
      sampleSerialNos.push(sn)
    }
  }

  for (const [rowIndex, row] of inspectForm.defectDetails.entries()) {
    row.measuredValues = Array.isArray(row.measuredValues) ? row.measuredValues.slice(0, sampleCount) : []
    const missingSampleIndex = row.measuredValues.findIndex((value: string) => String(value ?? '').trim() === '')
    if (missingSampleIndex >= 0 || row.measuredValues.length < sampleCount) {
      const missingIndex = missingSampleIndex >= 0 ? missingSampleIndex : row.measuredValues.length
      ElMessage.warning(t('qms.iqc.msgMissingMeasured', { row: rowIndex + 1, name: row.itemName || t('qms.iqc.inspectItem'), sample: missingIndex + 1 }))
      return
    }
    row.measured = row.measuredValues.join(', ')
    updateDetailResult(row)
  }
  submitting.value = true
  try {
    const res = await submitIqcInspection({
      id: inspectForm.id,
      inspectedQty: inspectForm.inspectedQty,
      defectQty: calculatedDefectQty.value,
      result: inspectForm.result,
      defectDetails: inspectForm.defectDetails,
      sampleSerialNos,
      remark: inspectForm.remark,
    })
    ElMessage.success(res?.switchingLog || t('qms.iqc.msgInspectSubmitted'))
    inspectVisible.value = false
    await loadOrders()
    if (rules.value.length) await loadRules()
  } finally {
    submitting.value = false
  }
}

async function handleDeleteOrder(row: any) {
  await ElMessageBox.confirm(t('qms.iqc.msgDeleteOrderConfirm', { orderNo: row.orderNo }), t('qms.common.deleteConfirmTitle'), { type: 'warning' })
  await deleteIqcOrder(row.id)
  ElMessage.success(t('qms.common.deleted'))
  await loadOrders()
}

function handleExportOrders() {
  exportIqcOrders(orderQuery)
}

function openRuleDialog(row?: any) {
  if (row) {
    ruleSupplierFallback.value = row.supplierId
      ? {
          value: row.supplierId,
          label: row.supplierCode ? `${row.supplierCode} - ${row.supplierName || ''}` : (row.supplierName || row.supplierId),
        }
      : null
    ruleItemFallback.value = row.itemId
      ? {
          value: row.itemId,
          label: row.itemCode ? `${row.itemCode} - ${row.itemName || ''}` : (row.itemName || row.itemId),
        }
      : null
    Object.assign(ruleForm, {
      id: row.id,
      supplierId: row.supplierId || '',
      itemId: row.itemId,
      inspectionLevel: row.inspectionLevel,
      aqlValue: row.aqlValue,
      currentStage: row.currentStage,
      exemptEnabled: row.exemptEnabled,
      exemptThreshold: row.exemptThreshold,
      tightenedRejectLimit: row.tightenedRejectLimit,
      remark: row.remark || '',
    })
  } else {
    ruleSupplierFallback.value = null
    ruleItemFallback.value = null
    Object.assign(ruleForm, {
      id: '',
      supplierId: '',
      itemId: '',
      inspectionLevel: 'GII',
      aqlValue: '1.0',
      currentStage: 'NORMAL',
      exemptEnabled: 'Y',
      exemptThreshold: 10,
      tightenedRejectLimit: 5,
      remark: '',
    })
  }
  ruleVisible.value = true
}

async function submitRule() {
  if (!ruleForm.itemId) {
    ElMessage.warning(t('qms.iqc.msgSelectRuleItem'))
    return
  }
  submitting.value = true
  try {
    await saveIqcRule({
      ...ruleForm,
      id: ruleForm.id || null,
      supplierId: ruleForm.supplierId || null,
    })
    ElMessage.success(t('qms.iqc.msgRuleSaved'))
    ruleVisible.value = false
    await loadRules()
  } finally {
    submitting.value = false
  }
}

async function handleDeleteRule(row: any) {
  await ElMessageBox.confirm(t('qms.iqc.msgDeleteRuleConfirm'), t('qms.common.deleteConfirmTitle'), { type: 'warning' })
  await deleteIqcRule(row.id)
  ElMessage.success(t('qms.common.deleted'))
  await loadRules()
}

onMounted(async () => {
  await loadOrders()
})
</script>

<style scoped>
.qms-iqc-page {
  padding: 4px;
}
.mb-8 {
  margin-bottom: 8px;
}
.mb-12 {
  margin-bottom: 12px;
}
.mb-16 {
  margin-bottom: 16px;
}
.kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}
.kpi-card {
  background: var(--el-fill-color-lighter);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 8px;
  padding: 12px 16px;
}
.kpi-label {
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.kpi-value {
  font-size: 24px;
  font-weight: 700;
  margin: 4px 0;
}
.kpi-sub {
  font-size: 12px;
  color: var(--el-text-color-placeholder);
}
.text-success {
  color: var(--el-color-success);
}
.text-danger {
  color: var(--el-color-danger);
}
.text-warning {
  color: var(--el-color-warning);
}
.text-muted {
  color: var(--el-text-color-secondary);
  font-size: 12px;
}
.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}
.toolbar-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.toolbar-left {
  display: flex;
  align-items: center;
  gap: 8px;
}
.pagination-bar {
  display: flex;
  justify-content: flex-end;
  margin-top: 12px;
}
.aql-calc-panel {
  background: var(--el-fill-color-lighter);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 10px;
  padding: 14px 16px;
}
.panel-title {
  font-size: 14px;
  font-weight: 700;
  margin-bottom: 10px;
}
.calc-result-banner {
  background: var(--el-color-primary-light-9);
  border: 1px solid var(--el-color-primary-light-7);
  border-radius: 8px;
  padding: 10px 14px;
}
.calc-badges {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 6px;
}
.calc-explain {
  font-size: 13px;
  color: var(--el-color-primary-dark-2);
}
.sample-col-header {
  display: flex;
  flex-direction: column;
  gap: 4px;
  line-height: 1.3;
}
.sample-sn-input {
  width: 100%;
  font-weight: 400;
}
.sample-sn-text {
  font-size: 12px;
  font-weight: 400;
  color: var(--el-text-color-regular);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
