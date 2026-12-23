<template>
  <div class="qms-iqc-page">
    <el-card shadow="never">
      <el-tabs v-model="activeTab" @tab-change="handleTabChange">
        <!-- ==================== Tab 1: IQC 来料抽样检验单 ==================== -->
        <el-tab-pane label="IQC 来料检验单" name="orders">
          <div class="kpi-grid mb-12">
            <div class="kpi-card">
              <div class="kpi-label">检验单总数</div>
              <div class="kpi-value">{{ orderSummary.total }}</div>
              <div class="kpi-sub">本页待检 {{ orderSummary.pending }} 单</div>
            </div>
            <div class="kpi-card is-success">
              <div class="kpi-label">合格 / 免检放行</div>
              <div class="kpi-value text-success">{{ orderSummary.pass }}</div>
              <div class="kpi-sub">其中免检放行 {{ orderSummary.exempt }} 批</div>
            </div>
            <div class="kpi-card is-danger">
              <div class="kpi-label">判退不合格 (FAIL)</div>
              <div class="kpi-value text-danger">{{ orderSummary.fail }}</div>
              <div class="kpi-sub">依据 Ac/Re 自动判定</div>
            </div>
            <div class="kpi-card is-warning">
              <div class="kpi-label">加严检验批次</div>
              <div class="kpi-value text-warning">{{ orderSummary.tightened }}</div>
              <div class="kpi-sub">遵循 GB/T 2828.1 转移规则</div>
            </div>
          </div>

          <el-form :model="orderQuery" inline class="search-form">
            <el-form-item label="检验单号">
              <el-input v-model="orderQuery.orderNo" placeholder="IQC单号" clearable style="width: 155px" @keyup.enter="searchOrders" />
            </el-form-item>
            <el-form-item label="批次号">
              <el-input v-model="orderQuery.lotNo" placeholder="Lot / 批次号" clearable style="width: 145px" @keyup.enter="searchOrders" />
            </el-form-item>
            <el-form-item label="供应商">
              <el-select v-model="orderQuery.supplierId" placeholder="全部" clearable filterable style="width: 175px">
                <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} - ${s.supplierName}`" :value="s.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="严格度">
              <el-select v-model="orderQuery.strictness" placeholder="全部" clearable style="width: 115px">
                <el-option v-for="o in STRICTNESS_OPTS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item label="判定结果">
              <el-select v-model="orderQuery.result" placeholder="全部" clearable style="width: 125px">
                <el-option label="待判定" value="PENDING" />
                <el-option label="合格(PASS)" value="PASS" />
                <el-option label="免检放行" value="EXEMPT_PASS" />
                <el-option label="不合格(FAIL)" value="FAIL" />
                <el-option label="特采放行" value="CONCESSION" />
              </el-select>
            </el-form-item>
            <el-form-item>
              <el-button type="primary" @click="searchOrders">查询</el-button>
              <el-button @click="resetOrderQuery">重置</el-button>
            </el-form-item>
          </el-form>

          <div class="toolbar-row mb-12">
            <div class="toolbar-left">
              <el-button v-perm="'qms:iqc:add'" type="primary" @click="openCreateOrder">新建 IQC 检验单</el-button>
              <el-button v-perm="'qms:iqc:export'" type="warning" plain @click="handleExportOrders">导出 Excel</el-button>
            </div>
          </div>

          <el-table v-loading="orderLoading" :data="orders" border stripe>
            <el-table-column label="检验单号" prop="orderNo" min-width="175" />
            <el-table-column label="关联入库单" prop="receiptNo" min-width="140" show-overflow-tooltip>
              <template #default="{ row }">{{ row.receiptNo || '-' }}</template>
            </el-table-column>
            <el-table-column label="供应商" min-width="140" show-overflow-tooltip>
              <template #default="{ row }">{{ row.supplierName || '-' }}</template>
            </el-table-column>
            <el-table-column label="物料" min-width="175" show-overflow-tooltip>
              <template #default="{ row }">
                <span class="mono">{{ row.itemCode }}</span> {{ row.itemName }}
              </template>
            </el-table-column>
            <el-table-column label="来料批次" prop="lotNo" min-width="130" />
            <el-table-column label="批量" width="90" align="right">
              <template #default="{ row }">{{ formatQty(row.lotQty) }}</template>
            </el-table-column>
            <el-table-column label="严格度" width="95" align="center">
              <template #default="{ row }">
                <DictTag code="qms_iqc_strictness" :value="row.strictness" />
              </template>
            </el-table-column>
            <el-table-column label="AQL 抽样方案" min-width="195" align="center">
              <template #default="{ row }">
                <span v-if="row.strictness === 'EXEMPT'" class="text-success">免检 (n=0)</span>
                <span v-else class="mono">
                  {{ row.inspectionLevel }} / AQL {{ row.aqlValue }} · 字码{{ row.sampleCodeLetter }} · n={{ row.sampleSize }} (Ac={{ row.acQty }}/Re={{ row.reQty }})
                </span>
              </template>
            </el-table-column>
            <el-table-column label="实抽/不良" width="95" align="center">
              <template #default="{ row }">
                <span>{{ row.inspectedQty }} / <b :class="row.defectQty > row.acQty ? 'text-danger' : 'text-success'">{{ row.defectQty }}</b></span>
              </template>
            </el-table-column>
            <el-table-column label="检验结果" width="105" align="center">
              <template #default="{ row }">
                <DictTag code="qms_iqc_result" :value="row.result" />
              </template>
            </el-table-column>
            <el-table-column label="转移逻辑说明" prop="switchingLog" min-width="210" show-overflow-tooltip />
            <el-table-column label="操作" width="170" align="center" fixed="right">
              <template #default="{ row }">
                <el-button
                  v-if="row.status !== 'COMPLETED'"
                  v-perm="'qms:iqc:inspect'"
                  link
                  type="primary"
                  @click="openInspectDialog(row)"
                >录入检验</el-button>
                <el-button v-else link type="info" @click="openInspectDialog(row, true)">查看详情</el-button>
                <el-button v-perm="'qms:iqc:remove'" link type="danger" @click="handleDeleteOrder(row)">删除</el-button>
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
        <el-tab-pane label="GB/T 2828.1 AQL 抽样表" name="aql">
          <div class="aql-calc-panel mb-16">
            <div class="panel-title">GB/T 2828.1 实时抽样方案计算器</div>
            <el-form :model="calcForm" inline>
              <el-form-item label="来料批量 (N)">
                <el-input-number v-model="calcForm.lotQty" :min="1" :max="10000000" style="width: 150px" />
              </el-form-item>
              <el-form-item label="检验水平">
                <el-select v-model="calcForm.inspectionLevel" style="width: 110px">
                  <el-option v-for="l in LEVEL_OPTS" :key="l" :label="l" :value="l" />
                </el-select>
              </el-form-item>
              <el-form-item label="AQL 接收质量限">
                <el-select v-model="calcForm.aqlValue" style="width: 110px">
                  <el-option v-for="v in AQL_OPTS" :key="v" :label="v" :value="v" />
                </el-select>
              </el-form-item>
              <el-form-item label="转移严格度">
                <el-select v-model="calcForm.strictness" style="width: 120px">
                  <el-option v-for="o in STRICTNESS_OPTS" :key="o.value" :label="o.label" :value="o.value" />
                </el-select>
              </el-form-item>
              <el-form-item>
                <el-button type="primary" @click="runAqlCalc">自动生成抽样方案</el-button>
              </el-form-item>
            </el-form>

            <div v-if="calcResult" class="calc-result-banner">
              <div class="calc-badges">
                <el-tag type="primary" effect="dark">样本字码：{{ calcResult.effectiveLetter }}</el-tag>
                <el-tag type="info" effect="dark">应抽样本量 n = {{ calcResult.sampleSize }}</el-tag>
                <el-tag type="success" effect="dark">接收数 Ac = {{ calcResult.acQty }}</el-tag>
                <el-tag type="danger" effect="dark">拒收数 Re = {{ calcResult.reQty }}</el-tag>
              </div>
              <div class="calc-explain">{{ calcResult.explanation }}</div>
            </div>
          </div>

          <div class="toolbar-row mb-12">
            <el-radio-group v-model="refTableType" size="small">
              <el-radio-button value="normal">正常检验一次抽样表 (表2-A)</el-radio-button>
              <el-radio-button value="tightened">加严检验一次抽样表 (表2-B)</el-radio-button>
              <el-radio-button value="reduced">放宽检验一次抽样表 (表2-C)</el-radio-button>
              <el-radio-button value="letters">批量-样本量字码表 (表1)</el-radio-button>
            </el-radio-group>
          </div>

          <el-table v-if="refTableType === 'letters'" :data="aqlTables.lotRanges || []" border stripe size="small">
            <el-table-column label="批量范围" prop="label" width="160" />
            <el-table-column v-for="lv in LEVEL_OPTS" :key="lv" :label="lv" align="center">
              <template #default="{ row }">{{ row.levels?.[lv] }}</template>
            </el-table-column>
          </el-table>

          <el-table v-else :data="activeRefRows" border stripe size="small">
            <el-table-column label="字码" prop="letter" width="70" align="center" fixed />
            <el-table-column label="样本量 n" prop="sampleSize" width="90" align="center" fixed />
            <el-table-column v-for="v in AQL_OPTS" :key="v" :label="`AQL ${v}`" align="center" min-width="82">
              <template #default="{ row }">
                <span :class="row[v] === '↓' || row[v] === '↑' ? 'text-muted' : 'mono'">{{ row[v] }}</span>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <!-- ==================== Tab 3: 免检 / 加严转移策略台账 ==================== -->
        <el-tab-pane label="免检与加严转移策略" name="rules">
          <el-alert
            type="info"
            :closable="false"
            class="mb-12"
            title="GB/T 2828.1 转移规则说明：正常→加严（近5批累计2批不合格）；加严→正常（连续5批合格）；正常→放宽（连续10批合格）；放宽→正常（出现1批不合格）；开启免检策略且连续合格达阈值自动转入【免检】，免检抽查不合格立即撤销并转【加严】。"
          />
          <div class="toolbar-row mb-12">
            <div class="toolbar-left">
              <el-button v-perm="'qms:iqc_rule:save'" type="primary" @click="openRuleDialog()">新增转移策略</el-button>
              <el-button @click="loadRules">刷新</el-button>
            </div>
          </div>

          <el-table v-loading="ruleLoading" :data="rules" border stripe>
            <el-table-column label="供应商" min-width="150" show-overflow-tooltip>
              <template #default="{ row }">{{ row.supplierName || '通用(所有供应商)' }}</template>
            </el-table-column>
            <el-table-column label="物料" min-width="180" show-overflow-tooltip>
              <template #default="{ row }">
                <span class="mono">{{ row.itemCode }}</span> {{ row.itemName }}
              </template>
            </el-table-column>
            <el-table-column label="水平 / AQL" width="120" align="center">
              <template #default="{ row }">{{ row.inspectionLevel }} / {{ row.aqlValue }}</template>
            </el-table-column>
            <el-table-column label="当前转移阶段" width="120" align="center">
              <template #default="{ row }">
                <DictTag code="qms_iqc_strictness" :value="row.currentStage" />
              </template>
            </el-table-column>
            <el-table-column label="连续合格 / 加严连退" width="160" align="center">
              <template #default="{ row }">
                <span class="text-success">{{ row.consecutivePass }} 批</span> /
                <span :class="row.stopReceivingAlert ? 'text-danger' : 'text-warning'">{{ row.consecutiveFail }} 批</span>
                <el-tag v-if="row.stopReceivingAlert" type="danger" size="small" style="margin-left: 4px">停收预警</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="近 5 批趋势" width="180" align="center">
              <template #default="{ row }">
                <span v-if="!row.recentResults?.length" class="text-muted">暂无历史</span>
                <el-tag
                  v-for="(r, idx) in row.recentResults"
                  :key="idx"
                  :type="r === 'PASS' ? 'success' : 'danger'"
                  size="small"
                  style="margin: 0 2px"
                >{{ r === 'PASS' ? '合' : '退' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="自动免检策略" width="145" align="center">
              <template #default="{ row }">
                <el-tag v-if="row.exemptEnabled === 'Y'" type="success" size="small">启用 (满{{ row.exemptThreshold }}批)</el-tag>
                <el-tag v-else type="info" size="small">未启用</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="140" align="center" fixed="right">
              <template #default="{ row }">
                <el-button v-perm="'qms:iqc_rule:save'" link type="primary" @click="openRuleDialog(row)">配置策略</el-button>
                <el-button v-perm="'qms:iqc_rule:remove'" link type="danger" @click="handleDeleteRule(row)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>
    </el-card>

    <!-- 新建 IQC 检验单弹窗 -->
    <el-dialog v-model="createVisible" title="新建 IQC 来料抽样检验单" width="700px" destroy-on-close>
      <el-form :model="createForm" label-width="115px">
        <el-form-item label="关联采购入库单">
          <el-select
            v-model="createForm.receiptId"
            placeholder="可选：选择采购入库单自动带出物料与批次，或下方手工选择"
            clearable
            filterable
            style="width: 100%"
            @change="onSelectReceipt"
          >
            <el-option v-for="r in receipts" :key="r.id" :label="`${r.billNo} (${r.supplierName || '无供应商'})`" :value="r.id" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="receiptLines.length > 1" label="入库单明细" required>
          <el-select v-model="selectedReceiptLineId" placeholder="选择该入库单中的物料明细" filterable style="width: 100%" @change="onSelectReceiptLine">
            <el-option
              v-for="line in receiptLines"
              :key="line.id"
              :label="`${line.needInspect ? '[待检] ' : ''}${line.itemCode} - ${line.itemName} / 批次 ${line.batchNo || '未填写'} / 数量 ${formatQty(line.qty)}`"
              :value="line.id"
            />
          </el-select>
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="供应商">
              <el-select v-model="createForm.supplierId" placeholder="选择供应商" clearable filterable :disabled="!!createForm.receiptId" style="width: 100%">
                <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} - ${s.supplierName}`" :value="s.id" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="物料" required>
              <el-select v-model="createForm.itemId" placeholder="选择物料" filterable :disabled="!!createForm.receiptId" style="width: 100%">
                <el-option v-for="p in items" :key="p.id" :label="`${p.itemCode} - ${p.itemName}`" :value="p.id" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="来料批次号">
              <el-input v-model="createForm.lotNo" placeholder="留空自动生成批次号" :disabled="!!createForm.receiptId" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="来料批量 (N)" required>
              <el-input-number v-model="createForm.lotQty" :min="1" :max="10000000" style="width: 100%" :disabled="!!createForm.receiptId" @change="previewCreateAql" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="12">
          <el-col :span="8">
            <el-form-item label="检验水平">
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
            <el-form-item label="严格度">
              <el-select v-model="createForm.strictness" placeholder="按转移策略自动" clearable style="width: 100%" @change="previewCreateAql">
                <el-option v-for="o in STRICTNESS_OPTS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>

        <div v-if="createPreview" class="calc-result-banner mb-12">
          <div class="calc-badges">
            <el-tag type="primary">字码 {{ createPreview.effectiveLetter }}</el-tag>
            <el-tag type="info">自动抽样量 n = {{ createPreview.sampleSize }}</el-tag>
            <el-tag type="success">Ac = {{ createPreview.acQty }}</el-tag>
            <el-tag type="danger">Re = {{ createPreview.reQty }}</el-tag>
          </div>
          <div class="calc-explain">{{ createPreview.explanation }}</div>
        </div>

        <el-form-item label="备注">
          <el-input v-model="createForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitCreateOrder">生成检验单</el-button>
      </template>
    </el-dialog>

    <!-- 录入 IQC 检验结果弹窗 -->
    <el-dialog v-model="inspectVisible" :title="inspectReadonly ? 'IQC 检验详情' : '录入 IQC 抽样检验结果'" width="min(1400px, 95vw)" destroy-on-close>
      <el-descriptions v-if="currentOrder" :column="3" border size="small" class="mb-12">
        <el-descriptions-item label="检验单号">{{ currentOrder.orderNo }}</el-descriptions-item>
        <el-descriptions-item label="物料">{{ currentOrder.itemCode }} {{ currentOrder.itemName }}</el-descriptions-item>
        <el-descriptions-item label="批次 / 批量">{{ currentOrder.lotNo }} / {{ formatQty(currentOrder.lotQty) }}</el-descriptions-item>
        <el-descriptions-item label="严格度">{{ strictnessText(currentOrder.strictness) }}</el-descriptions-item>
        <el-descriptions-item label="AQL 方案">{{ currentOrder.inspectionLevel }} / AQL {{ currentOrder.aqlValue }} / 字码 {{ currentOrder.sampleCodeLetter }}</el-descriptions-item>
        <el-descriptions-item label="抽样判定标准">n={{ currentOrder.sampleSize }}, Ac={{ currentOrder.acQty }}, Re={{ currentOrder.reQty }}</el-descriptions-item>
      </el-descriptions>

      <el-form :model="inspectForm" label-width="95px" :disabled="inspectReadonly || !!resultsExcelBusy">
        <el-row :gutter="12">
          <el-col :span="8">
            <el-form-item label="实际抽检数">
              <el-input-number v-model="inspectForm.inspectedQty" :min="0" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="发现不良数">
              <el-input-number :model-value="inspectReadonly ? inspectForm.defectQty : calculatedDefectQty" disabled style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="判定模式">
              <el-select v-model="inspectForm.result" style="width: 100%">
                <el-option label="按 Ac/Re 自动判定" value="AUTO" />
                <el-option label="合格 (PASS)" value="PASS" />
                <el-option label="不合格 (FAIL)" value="FAIL" />
                <el-option label="特采放行 (CONCESSION)" value="CONCESSION" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>

        <div class="toolbar-row mb-8">
          <div class="toolbar-left">
            <span style="font-weight: 600">检验项明细</span>
            <el-switch
              v-if="!inspectReadonly || inspectForm.recordSerialNos"
              v-model="inspectForm.recordSerialNos"
              :disabled="inspectReadonly || !!resultsExcelBusy"
              size="small"
              active-text="录入产品序列号"
            />
          </div>
          <div v-if="!inspectReadonly">
            <el-button size="small" :loading="resultsExcelBusy === 'download'" :disabled="submitting || !!resultsExcelBusy" @click="handleDownloadResultsTemplate">下载结果模板</el-button>
            <el-button size="small" :loading="resultsExcelBusy === 'import'" :disabled="submitting || !!resultsExcelBusy" @click="resultsExcelInput?.click()">导入 Excel</el-button>
            <input ref="resultsExcelInput" type="file" accept=".xlsx" hidden @change="handleImportResults" />
            <el-button size="small" type="primary" plain :disabled="!!resultsExcelBusy" @click="addDefectRow">新增检验项</el-button>
          </div>
        </div>
        <div v-if="!inspectReadonly" class="text-muted mb-12">
          结果模板按实际抽检数生成样本列{{ inspectForm.recordSerialNos ? '（含第 2 行产品序列号）' : '' }}，请勿修改表头或检验项信息。导入时只回填非空内容，不会自动提交。
        </div>
        <el-table :data="inspectForm.defectDetails" border size="small" class="mb-12">
          <el-table-column label="类别" prop="category" width="90" />
          <el-table-column label="检验项目" prop="itemName" min-width="130">
            <template #default="{ row }">
              <el-input v-if="!inspectReadonly && !row.standard" v-model="row.itemName" size="small" placeholder="检验项目" />
              <span v-else>{{ row.itemName }}</span>
            </template>
          </el-table-column>
          <el-table-column label="下限" prop="lowerLimit" width="95" align="center">
            <template #default="{ row }">{{ row.lowerLimit || '-' }}</template>
          </el-table-column>
          <el-table-column label="上限" prop="upperLimit" width="95" align="center">
            <template #default="{ row }">{{ row.upperLimit || '-' }}</template>
          </el-table-column>
          <el-table-column label="固定值" prop="fixedValue" width="100" align="center">
            <template #default="{ row }">{{ row.fixedValue || '-' }}</template>
          </el-table-column>
          <el-table-column
            v-for="sampleIndex in measurementIndexes"
            :key="sampleIndex"
            :min-width="inspectForm.recordSerialNos ? 150 : 115"
          >
            <template #header>
              <div class="sample-col-header">
                <span>{{ sampleIndex }}#</span>
                <template v-if="inspectForm.recordSerialNos">
                  <el-input
                    v-if="!inspectReadonly"
                    :model-value="inspectForm.sampleSerialNos[sampleIndex - 1] ?? ''"
                    size="small"
                    placeholder="产品序列号"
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
                :placeholder="`${sampleIndex}# 实测值`"
                @update:model-value="(value: string) => updateMeasuredValue(row, sampleIndex - 1, value)"
              />
            </template>
          </el-table-column>
          <el-table-column label="校验结果" width="95" align="center">
            <template #default="{ row }">
              <el-tag :type="detailResult(row) === 'PASS' ? 'success' : detailResult(row) === 'FAIL' ? 'danger' : 'info'" size="small">
                {{ detailResult(row) === 'PASS' ? '合格' : detailResult(row) === 'FAIL' ? '不合格' : '待录入' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column v-if="!inspectReadonly" label="" width="60" align="center">
            <template #default="{ $index }">
              <el-button link type="danger" @click="inspectForm.defectDetails.splice($index, 1)">删除</el-button>
            </template>
          </el-table-column>
        </el-table>

        <el-form-item label="检验备注">
          <el-input v-model="inspectForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>

      <el-alert v-if="currentOrder?.switchingLog" type="info" :closable="false" :title="`转移判定日志：${currentOrder.switchingLog}`" />

      <template #footer>
        <el-button @click="inspectVisible = false">关闭</el-button>
        <el-button v-if="!inspectReadonly" type="primary" :loading="submitting" :disabled="!!resultsExcelBusy" @click="submitInspect">提交判定并触发转移</el-button>
      </template>
    </el-dialog>

    <!-- 转移策略配置弹窗 -->
    <el-dialog v-model="ruleVisible" title="配置 IQC 抽样与免检/加严转移策略" width="560px" destroy-on-close>
      <el-form :model="ruleForm" label-width="125px">
        <el-form-item label="供应商">
          <el-select v-model="ruleForm.supplierId" placeholder="留空表示该物料通用策略" clearable filterable style="width: 100%">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} - ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="物料" required>
          <el-select v-model="ruleForm.itemId" placeholder="选择物料" filterable style="width: 100%">
            <el-option v-for="p in items" :key="p.id" :label="`${p.itemCode} - ${p.itemName}`" :value="p.id" />
          </el-select>
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="默认检验水平">
              <el-select v-model="ruleForm.inspectionLevel" style="width: 100%">
                <el-option v-for="l in LEVEL_OPTS" :key="l" :label="l" :value="l" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="默认 AQL">
              <el-select v-model="ruleForm.aqlValue" style="width: 100%">
                <el-option v-for="v in AQL_OPTS" :key="v" :label="v" :value="v" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="当前转移阶段">
          <el-select v-model="ruleForm.currentStage" style="width: 100%">
            <el-option v-for="o in STRICTNESS_OPTS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="启用自动免检">
          <el-switch v-model="ruleForm.exemptEnabled" active-value="Y" inactive-value="N" active-text="开启" inactive-text="关闭" />
        </el-form-item>
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="免检连续合格批">
              <el-input-number v-model="ruleForm.exemptThreshold" :min="3" :max="50" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="加严停收拒收限">
              <el-input-number v-model="ruleForm.tightenedRejectLimit" :min="2" :max="20" style="width: 100%" />
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="备注">
          <el-input v-model="ruleForm.remark" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="ruleVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitRule">保存策略</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { DictTag } from '@/kernel'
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
  saveIqcRule,
  submitIqcInspection,
  type IqcItemOption,
  type IqcReceiptLineOption,
  type IqcReceiptOption,
  type IqcResultsExcelSpec,
  type IqcSupplierOption,
} from '../../api/iqc'

const activeTab = ref('orders')
const LEVEL_OPTS = ['S1', 'S2', 'S3', 'S4', 'GI', 'GII', 'GIII']
const AQL_OPTS = ['0.065', '0.10', '0.15', '0.25', '0.40', '0.65', '1.0', '1.5', '2.5', '4.0', '6.5']
const STRICTNESS_OPTS = [
  { label: '正常检验', value: 'NORMAL' },
  { label: '加严检验', value: 'TIGHTENED' },
  { label: '放宽检验', value: 'REDUCED' },
  { label: '免检放行', value: 'EXEMPT' },
]

const suppliers = ref<IqcSupplierOption[]>([])
const items = ref<IqcItemOption[]>([])
const receipts = ref<IqcReceiptOption[]>([])
const receiptLines = ref<IqcReceiptLineOption[]>([])
const selectedReceiptLineId = ref('')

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
  return STRICTNESS_OPTS.find((i) => i.value === s)?.label || s || '-'
}

async function loadBaseOptions() {
  const res = await getIqcOptions()
  suppliers.value = res.suppliers || []
  items.value = res.items || []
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
  createPreview.value = null
  createVisible.value = true
  previewCreateAql()
}

async function onSelectReceipt(receiptId: string) {
  receiptLines.value = []
  selectedReceiptLineId.value = ''
  Object.assign(createForm, { receiptNo: '', supplierId: '', itemId: '', lotNo: '', lotQty: 500 })
  if (!receiptId) {
    previewCreateAql()
    return
  }
  const detail = await getIqcReceiptOption(receiptId)
  if (!detail) return
  createForm.receiptNo = detail.billNo
  createForm.supplierId = detail.supplierId || ''
  receiptLines.value = detail.lines || []
  if (receiptLines.value.length === 1) {
    selectedReceiptLineId.value = receiptLines.value[0].id
    onSelectReceiptLine(selectedReceiptLineId.value)
  } else if (receiptLines.value.length > 1) {
    createPreview.value = null
  } else {
    ElMessage.warning('该入库单没有物料明细')
  }
}

function onSelectReceiptLine(lineId: string) {
  const line = receiptLines.value.find((item) => item.id === lineId)
  if (!line) {
    Object.assign(createForm, { itemId: '', lotNo: '', lotQty: 0 })
    createPreview.value = null
    return
  }
  createForm.itemId = line.itemId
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
    ElMessage.warning('请选择检验物料')
    return
  }
  if (!createForm.lotQty || Number(createForm.lotQty) <= 0) {
    ElMessage.warning('请输入大于 0 的来料批量')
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
    ElMessage.success('IQC 检验单已生成')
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
    ElMessage.warning('请输入大于 0 的整数作为实际抽检数')
    return
  }
  if (!inspectForm.defectDetails.length) {
    ElMessage.warning('请先确认检验项明细，再下载或导入结果模板')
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
    ElMessage.warning('请选择 .xlsx 格式的 Excel 文件')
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
      ElMessage.success(`已导入 ${importedSerialCount} 个产品序列号、${importedCount} 个实测值，确认后请提交判定`)
    } else {
      ElMessage.success(`已导入 ${importedCount} 个实测值，确认后请提交判定`)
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
    ElMessage.warning('请输入实际抽检数')
    return
  }

  let sampleSerialNos: string[] = []
  if (inspectForm.recordSerialNos && sampleCount > 0) {
    const seen = new Set<string>()
    for (let i = 0; i < sampleCount; i++) {
      const sn = String(inspectForm.sampleSerialNos?.[i] ?? '').trim()
      if (!sn) {
        ElMessage.warning(`请输入 ${i + 1}# 样本的产品序列号`)
        return
      }
      if (seen.has(sn)) {
        ElMessage.warning(`产品序列号「${sn}」重复，请检查`)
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
      ElMessage.warning(`第 ${rowIndex + 1} 行「${row.itemName || '检验项目'}」的 ${missingIndex + 1}# 实测值未录入`)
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
    ElMessage.success(res?.switchingLog || 'IQC 检验结果已提交')
    inspectVisible.value = false
    await loadOrders()
    if (rules.value.length) await loadRules()
  } finally {
    submitting.value = false
  }
}

async function handleDeleteOrder(row: any) {
  await ElMessageBox.confirm(`确定删除 IQC 检验单 [${row.orderNo}] 吗？`, '删除确认', { type: 'warning' })
  await deleteIqcOrder(row.id)
  ElMessage.success('已删除')
  await loadOrders()
}

function handleExportOrders() {
  exportIqcOrders(orderQuery)
}

function openRuleDialog(row?: any) {
  if (row) {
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
    Object.assign(ruleForm, {
      id: '',
      supplierId: '',
      itemId: items.value[0]?.id || '',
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
    ElMessage.warning('请选择物料')
    return
  }
  submitting.value = true
  try {
    await saveIqcRule({
      ...ruleForm,
      id: ruleForm.id || null,
      supplierId: ruleForm.supplierId || null,
    })
    ElMessage.success('转移策略已保存')
    ruleVisible.value = false
    await loadRules()
  } finally {
    submitting.value = false
  }
}

async function handleDeleteRule(row: any) {
  await ElMessageBox.confirm('确定删除该抽样转移策略吗？', '删除确认', { type: 'warning' })
  await deleteIqcRule(row.id)
  ElMessage.success('已删除')
  await loadRules()
}

onMounted(async () => {
  await loadBaseOptions()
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
