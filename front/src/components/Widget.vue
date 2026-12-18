<template>
    <div>
        <Chart v-if="w.chart" :chart="w.chart" :selection="{}" @select="chartZoom" :doc="doc_link" />
        <ChartGroup
            v-if="w.chart_group"
            :title="w.chart_group.title"
            :charts="w.chart_group.charts"
            :selection="{}"
            @select="chartZoom"
            :doc="doc_link"
        />
        <DependencyMap v-if="w.dependency_map" :nodes="w.dependency_map.nodes" :links="w.dependency_map.links" />
        <template v-if="w.table">
            <div v-if="w.table.title" class="table-title text-subtitle-2">{{ w.table.title }}</div>
            <Table :header="w.table.header" :rows="w.table.rows" />
        </template>
        <Heatmap v-if="w.heatmap" :heatmap="w.heatmap" :selection="heatmapSelection" @select="heatmapDrillDown" />
        <div v-if="w.flamegraph">
            <div style="font-size: 14px" v-html="w.flamegraph.title"></div>
            <FlameGraphNode
                :node="w.flamegraph.root"
                :parent="w.flamegraph.root"
                :root="w.flamegraph.root"
                :diff="fgDiff"
                :unit="fgUnit"
                :limit="0.5"
            />
        </div>
        <AppLogs v-if="w.logs" :appId="w.logs.application_id" :check="w.logs.check" />
        <LogPatterns v-if="w.log_patterns" :patterns="w.log_patterns" />
        <Profiling v-if="w.profiling" :appId="w.profiling.application_id" />
        <AppTraces v-if="w.tracing" :appId="w.tracing.application_id" />
        <h2 v-if="w.group_header" class="group-header text-h6">{{ w.group_header }}</h2>
    </div>
</template>

<script>
import Chart from './Chart';
import ChartGroup from './ChartGroup';
import DependencyMap from './DependencyMap';
import Table from './Table';
import Heatmap from './Heatmap';
import FlameGraphNode from './FlameGraphNode.vue';
import AppLogs from '../views/AppLogs.vue';
import LogPatterns from './LogPatterns.vue';
import Profiling from '../views/Profiling';
import AppTraces from '../views/AppTraces.vue';

export default {
    props: {
        w: Object,
    },

    components: { Chart, ChartGroup, DependencyMap, Table, Heatmap, FlameGraphNode, AppLogs, LogPatterns, Profiling, AppTraces },

    computed: {
        heatmapSelection() {
            const hm = this.w.heatmap;
            return hm && hm.drill_down_link ? {} : null;
        },
        doc_link() {
            const l = this.w.doc_link;
            if (!l) {
                return null;
            }
            return `https://docs.coroot.com/${l.group}/${l.item}${l.hash ? '#' + l.hash : ''}`;
        },
        fgUnit() {
            const fg = this.w.flamegraph;
            return fg ? fg.type.split(':')[2] || '' : '';
        },
        fgDiff() {
            const fg = this.w.flamegraph;
            if (!fg || !fg.diff || !fg.root) {
                return 0;
            }
            const md = (root, node) => {
                const base = (node.total - node.comp) / (root.total - root.comp);
                const comp = node.comp / root.comp;
                const d = Math.abs(comp - base);
                return Math.max(d, ...(node.children || []).map((ch) => md(root, ch)));
            };
            return Math.max(5, md(fg.root, fg.root) * 100);
        },
    },

    methods: {
        chartZoom(s) {
            const { from, to } = s.selection;
            const query = { ...this.$route.query, from, to };
            this.$router.push({ query }).catch((err) => err);
        },
        heatmapDrillDown(s) {
            const hm = this.w.heatmap;
            if (hm && hm.drill_down_link && s.x1) {
                const tsRange = `${s.x1 || ''}-${s.x2 || ''}`;
                const durRange = `${s.y1 || ''}-${s.y2 || ''}`;
                const trace = `::${tsRange}:${durRange}:`;
                const { from, to } = this.w.heatmap.ctx;
                const query = { ...this.$route.query, from, to, trace };
                this.$router.push({ ...hm.drill_down_link, query }).catch((err) => err);
            }
        },
    },
};
</script>

<style scoped>
.group-header {
    padding: 4px 8px;
    background-color: var(--background-color-hi);
    border-radius: 4px;
}
.table-title {
    margin: 8px 0 4px;
}
</style>
