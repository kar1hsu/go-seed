<script setup lang="ts">
import PageHeader from '../../../components/PageHeader.vue'
import {
  ElDescriptions,
  ElDescriptionsItem,
  ElTable,
  ElTableColumn,
} from 'element-plus'
import { project } from '../../../app/project'
const stack = Object.entries(project.dependencies).map(([name, version]) => ({
  name,
  version,
}))
</script>
<template>
  <PageHeader title="项目信息" />
  <div class="docs-grid">
    <section class="panel">
      <div class="panel-heading"><h2>基本信息</h2></div>
      <div class="panel-body">
        <ElDescriptions :column="1" border
          ><ElDescriptionsItem label="项目名称">{{
            project.name
          }}</ElDescriptionsItem
          ><ElDescriptionsItem label="管理端版本">{{
            project.version
          }}</ElDescriptionsItem
          ><ElDescriptionsItem label="源码版本"
            ><code>{{ project.revision }}</code></ElDescriptionsItem
          ><ElDescriptionsItem v-if="project.builtAt" label="构建时间">
            <time :datetime="project.builtAt">{{
              new Date(project.builtAt).toLocaleString('zh-CN', {
                hour12: false,
                timeZoneName: 'short',
              })
            }}</time> </ElDescriptionsItem
          ><ElDescriptionsItem v-if="project.repository" label="项目仓库"
            ><a
              class="text-link"
              :href="project.repository"
              target="_blank"
              rel="noopener noreferrer"
              >{{ project.repository }}</a
            ></ElDescriptionsItem
          ><ElDescriptionsItem label="后端架构"
            >go-zero · API / RPC / Worker / Scheduler · GORM</ElDescriptionsItem
          ></ElDescriptions
        >
      </div>
    </section>
    <section class="panel">
      <div class="panel-heading">
        <h2>前端依赖</h2>
        <span class="panel-caption">来自 package.json</span>
      </div>
      <div class="panel-table">
        <ElTable :data="stack"
          ><ElTableColumn
            prop="name"
            label="依赖"
            min-width="210" /><ElTableColumn
            prop="version"
            label="版本"
            min-width="100"
        /></ElTable>
      </div>
    </section>
  </div>
</template>
