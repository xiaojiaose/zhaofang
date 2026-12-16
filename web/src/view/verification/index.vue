<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true" :model="searchInfo">
        <el-form-item label="手机号">
          <el-input v-model="searchInfo.phone" clearable placeholder="请输入手机号" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="handleSearch">查询</el-button>
          <el-button @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <div class="gva-table-box">
      <el-table :data="tableData" border stripe>
        <el-table-column prop="identityType" label="身份" min-width="100">
          <template #default="scope">
            <template v-if="scope.row.identityType === 'agent'"> 经纪人 </template>
            <el-tag
              v-if="scope.row.identityType === 'landlord'"
              type="primary"
              size="small"
            >
              房东
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="phone" label="手机号" min-width="150" />
        <el-table-column prop="realNameMasked" label="姓名" min-width="120" />
        <el-table-column prop="maskedIdNumber" label="证件号" min-width="180" />
        <el-table-column label="提交时间" min-width="170">
          <template #default="scope">
            {{ formatDate(scope.row.UpdatedAt) }}
          </template>
        </el-table-column>
        <el-table-column prop="result" label="核验结果" min-width="120">
          <template #default="scope">
            <el-tag
              :type="scope.row.result === 'verified' ? 'success' : 'danger'"
              size="small"
            >
              {{ scope.row.result === 'verified' ? '一致' : '不一致' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" min-width="100" fixed="right">
          <template #default="scope">
            <el-button link type="danger" @click="handleDelete(scope.row)">
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="gva-pagination">
        <el-pagination
          :current-page="page"
          :page-size="pageSize"
          :page-sizes="[10, 30, 50, 100]"
          :total="total"
          layout="total, sizes, prev, pager, next, jumper"
          @current-change="handleCurrentChange"
          @size-change="handleSizeChange"
        />
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref } from "vue";
import { ElMessage, ElMessageBox } from "element-plus";
import { getVerificationList, deleteVerification } from "@/api/verification";
import {formatDate} from '@/utils/format'

defineOptions({
  name: "Verification",
});

const defaultSearchInfo = () => ({ phone: "" });

const searchInfo = ref(defaultSearchInfo());
const tableData = ref([]);
const page = ref(1);
const pageSize = ref(10);
const total = ref(0);

const getTableData = async () => {
  const res = await getVerificationList({
    page: page.value,
    pageSize: pageSize.value,
    ...searchInfo.value,
  });
  if (res.code === 0) {
    tableData.value = res.data.list;
    total.value = res.data.total;
  }
};

const handleSearch = () => {
  page.value = 1;
  getTableData();
};

const handleReset = () => {
  searchInfo.value = defaultSearchInfo();
  page.value = 1;
  getTableData();
};

const handleDelete = async (row) => {
  await ElMessageBox.confirm(`确认删除 ${row.realNameMasked} 的实名记录吗？`, "提示", {
    confirmButtonText: "确定",
    cancelButtonText: "取消",
    type: "warning",
  });
  const res = await deleteVerification(row.ID);
  if (res.code === 0) {
    ElMessage.success("删除成功");
    getTableData();
  } else {
    ElMessage.error(res.msg || "删除失败");
  }
};

const handleCurrentChange = (val) => {
  page.value = val;
  getTableData();
};

const handleSizeChange = (val) => {
  pageSize.value = val;
  getTableData();
};

getTableData();
</script>

<style lang="scss" scoped></style>
