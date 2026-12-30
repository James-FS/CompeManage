<script setup>
import { ref, reactive, onMounted } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { User, Trophy, Money, Document, ArrowLeft } from '@element-plus/icons-vue';
import RequestIssue from '@/components/RequestIssue.vue';
import { listFeedback } from '@/utils/requestFeedback';
import api from '@/api';
import { normalizeFileAttachments } from '@/utils/fileAttachments';

const route = useRoute();
const router = useRouter();
const loading = ref(true);
const loadIssue = ref(null);

const compId = route.params.id;

// 核心统计指标
const stats = reactive({
    participantCount: 0, // 参赛人数
    awardTotal: 0,       // 获奖总数
    awardAppearances: 0,
    awardStudentCount: 0,
    notAwardedCount: null,
    expenseTotal: 0,     // 经费总额
    fileCount: 0         // 附件数量
});

// 详细数据
const detailData = reactive({
    comp_name: '',
    organizer: '',
    undertaker: '',
    college_info: { name: '' },
    manager: '',
    time_range: '',
    summary_content: '', // 总结正文
    award_list: [],      // 获奖详情
    expense_list: [],    // 经费详情
    files: []            // 附件列表
});

// 数据加载
const loadData = async () => {
    loading.value = true;
    loadIssue.value = null;
    try {
        const { data } = await api.getSummaryDetail(compId, { handleErrorLocally: true });

        detailData.comp_name = data.comp_name;
        detailData.organizer = data.organizer || '';
        detailData.undertaker = data.undertaker || '';
        detailData.college_info.name = data.college_info?.name || '';
        detailData.manager = data.manager || '';
        detailData.time_range = data.time_range || '';
        detailData.summary_content = data.summary_content || '';
        detailData.award_list = data.award_stats || [];
        detailData.expense_list = data.expenses || [];
        detailData.files = normalizeFileAttachments(data.attachments || []);

        stats.participantCount = data.participant_count;
        stats.awardTotal = data.award_total;
        stats.awardAppearances = data.award_appearances;
        stats.awardStudentCount = data.award_student_count;
        stats.notAwardedCount = data.not_awarded_count;
        stats.expenseTotal = data.expense_total || 0;
        stats.fileCount = detailData.files.length;
    } catch (error) {
        loadIssue.value = listFeedback(error, '赛事总结');
    } finally {
        loading.value = false;
    }
};

const handleBack = () => {
    router.push({ name: 'SummaryList' });
};

onMounted(() => {
    loadData();
});
</script>

<template>
    <div class="summary-detail-container" v-loading="loading">
        <RequestIssue :issue="loadIssue" retry @retry="loadData" />
        <template v-if="!loading && !loadIssue">
        <!-- 赛事基本信息卡片 -->
        <el-card class="info-card" shadow="never">
            <el-descriptions :column="4" border>
                <el-descriptions-item label="赛事名称">{{ detailData.comp_name }}</el-descriptions-item>
                <el-descriptions-item label="主办单位">{{ detailData.organizer }}</el-descriptions-item>
                <el-descriptions-item label="承办单位">{{ detailData.undertaker }}</el-descriptions-item>
                <el-descriptions-item label="所属单位">{{ detailData.college_info?.name || '-' }}</el-descriptions-item>
                <el-descriptions-item label="赛事负责人">{{ detailData.manager }}</el-descriptions-item>
                <el-descriptions-item label="举办时间" :span="2">{{ detailData.time_range }}</el-descriptions-item>
            </el-descriptions>
        </el-card>

        <el-row :gutter="20" class="stats-row">
            <el-col :span="6">
                <el-card shadow="hover" class="stat-card">
                    <div class="stat-item">
                        <div class="stat-icon bg-blue">
                            <el-icon><User /></el-icon>
                        </div>
                        <div class="stat-info">
                            <div class="label">普通报名已通过</div>
                            <div class="value">{{ stats.participantCount }} <span class="unit">人</span></div>
                        </div>
                    </div>
                </el-card>
            </el-col>
            <el-col :span="6">
                <el-card shadow="hover" class="stat-card">
                    <div class="stat-item">
                        <div class="stat-icon bg-orange">
                            <el-icon><Trophy /></el-icon>
                        </div>
                        <div class="stat-info">
                            <div class="label">整届获奖总数</div>
                            <div class="value">{{ stats.awardTotal }} <span class="unit">项</span></div>
                        </div>
                    </div>
                </el-card>
            </el-col>
            <el-col :span="6">
                <el-card shadow="hover" class="stat-card">
                    <div class="stat-item">
                        <div class="stat-icon bg-green">
                            <el-icon><Money /></el-icon>
                        </div>
                        <div class="stat-info">
                            <div class="label">经费总支</div>
                            <div class="value">{{ stats.expenseTotal }} <span class="unit">元</span></div>
                        </div>
                    </div>
                </el-card>
            </el-col>
            <el-col :span="6">
                <el-card shadow="hover" class="stat-card">
                    <div class="stat-item">
                        <div class="stat-icon bg-purple">
                            <el-icon><Document /></el-icon>
                        </div>
                        <div class="stat-info">
                            <div class="label">附件材料</div>
                            <div class="value">{{ stats.fileCount }} <span class="unit">份</span></div>
                        </div>
                    </div>
                </el-card>
            </el-col>
        </el-row>

        <el-row :gutter="20" class="content-row">
            <el-col :span="16">
                <el-card class="detail-card" shadow="never">
                    <template #header>
                        <div class="card-header">
                            <span>赛事总结报告</span>
                        </div>
                    </template>
                    
                    <div class="summary-text-box">
                        <pre>{{ detailData.summary_content }}</pre>
                    </div>

                    <div class="mt-20">
                        <div class="sub-title">附件下载</div>
                        <div class="file-list">
                            <div v-for="(file, index) in detailData.files" :key="index" class="file-item">
                                <el-icon class="mr-5"><Document /></el-icon>
                                <el-link type="primary" :href="file.url">{{ file.name }}</el-link>
                            </div>
                        </div>
                    </div>
                </el-card>
            </el-col>

            <el-col :span="8">
                <el-card class="detail-card mb-20" shadow="never">
                    <template #header><span>获奖情况分布</span></template>
                    <p>获奖 {{ stats.awardAppearances }} 人次 · {{ stats.awardStudentCount }} 人</p>
                    <p>未获奖人数：{{ stats.notAwardedCount == null ? '报名名单数据不足' : `${stats.notAwardedCount} 人` }}</p>
                    <el-table :data="detailData.award_list" stripe style="width: 100%" size="small">
                        <el-table-column prop="level" label="奖项等级" />
                        <el-table-column prop="count" label="获奖项目数" align="right" />
                        <template #empty>
                            <el-empty description="暂无获奖数据" :image-size="60" />
                        </template>
                    </el-table>
                </el-card>

                <el-card class="detail-card" shadow="never">
                    <template #header><span>经费使用明细</span></template>
                    <el-table :data="detailData.expense_list" stripe style="width: 100%" size="small" show-summary>
                        <el-table-column prop="usage" label="用途" show-overflow-tooltip />
                        <el-table-column prop="amount" label="金额" align="right" width="80"/>
                        <template #empty>
                            <el-empty description="暂无经费记录" :image-size="60" />
                        </template>
                    </el-table>
                </el-card>
            </el-col>
        </el-row>
        </template>
    </div>
</template>

<style scoped lang="scss">
.summary-detail-container {
    padding: 20px;
    background-color: var(--background-color);
    min-height: 100%;

    // 基本信息卡片
    .info-card {
        margin-bottom: 20px;
        border-radius: var(--card-radius);
        border: none;
        box-shadow: var(--card-shadow);

        :deep(.el-descriptions) {
            background: #fff;
        }
    }

    // 统计卡片样式
    .stats-row {
        margin-bottom: 20px;
        .stat-card {
            border: none;
            .stat-item {
                display: flex;
                align-items: center;
                padding: 10px 0;
                
                .stat-icon {
                    width: 50px;
                    height: 50px;
                    border-radius: 50%;
                    display: flex;
                    align-items: center;
                    justify-content: center;
                    margin-right: 15px;
                    color: #fff;
                    font-size: 24px;
                    
                    &.bg-blue { background-color: #409EFF; box-shadow: 0 4px 10px rgba(64, 158, 255, 0.3); }
                    &.bg-orange { background-color: #E6A23C; box-shadow: 0 4px 10px rgba(230, 162, 60, 0.3); }
                    &.bg-green { background-color: #67C23A; box-shadow: 0 4px 10px rgba(103, 194, 58, 0.3); }
                    &.bg-purple { background-color: #909399; box-shadow: 0 4px 10px rgba(144, 147, 153, 0.3); }
                }

                .stat-info {
                    .label { font-size: 14px; color: #909399; margin-bottom: 5px; }
                    .value { font-size: 24px; font-weight: bold; color: #303133; }
                    .unit { font-size: 12px; color: #909399; font-weight: normal; margin-left: 2px; }
                }
            }
        }
    }

    .detail-card {
        border-radius: var(--card-radius);
        border: none;
        box-shadow: var(--card-shadow);
        
        :deep(.el-card__header) {
            padding: 15px 20px;
            font-weight: bold;
            border-bottom: 1px solid #EBEEF5;
        }
    }

    .summary-text-box {
        background-color: #f9f9f9;
        padding: 20px;
        border-radius: var(--card-radius);
        border: 1px dashed #dcdfe6;
        min-height: 200px;
        
        pre {
            white-space: pre-wrap; /* 保持换行 */
            word-wrap: break-word;
            font-family: inherit;
            color: #606266;
            line-height: 1.6;
            margin: 0;
        }
    }

    .sub-title {
        font-size: 14px;
        font-weight: bold;
        color: #303133;
        margin-bottom: 10px;
        border-left: 3px solid #409EFF;
        padding-left: 8px;
    }

    .file-list {
        display: flex;
        flex-direction: column;
        gap: 8px;
        
        .file-item {
            display: flex;
            align-items: center;
            font-size: 14px;
            .mr-5 { margin-right: 5px; }
        }
    }

    .mb-20 { margin-bottom: 20px; }
    .mt-20 { margin-top: 20px; }
}
</style>
