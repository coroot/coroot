<template>
    <Views :loading="loading" :error="error">
        <template v-if="name" #subtitle>{{ name }}</template>

        <template v-if="node">
            <div v-if="node.status === 'unknown'" class="text-center">
                This node is present in the Kubernetes cluster, but it seems that coroot-node-agent is not installed.
            </div>
            <template v-else>
                <Dashboard :name="name" :widgets="node.widgets" class="mt-3" />
                <h2 class="logs-header text-h6 mt-5 mb-3">Node logs</h2>
                <Logs
                    :show-sources="false"
                    :default-filters="logsFilters"
                    :hidden-attributes="['host.name']"
                    :columns="[
                        { key: 'date', label: 'Date' },
                        { key: 'application', label: 'Service' },
                        { key: 'message', label: 'Message' },
                    ]"
                />
            </template>
        </template>
        <NoData v-else-if="!loading && !error" />
    </Views>
</template>

<script>
import Views from '@/views/Views.vue';
import Dashboard from '../components/Dashboard';
import NoData from '../components/NoData';
import Logs from '@/components/Logs.vue';

export default {
    props: {
        id: String,
    },

    components: { Views, Dashboard, NoData, Logs },

    data() {
        return {
            node: null,
            loading: false,
            error: '',
        };
    },

    computed: {
        name() {
            return this.$utils.nodeId(this.id).name;
        },
        logsFilters() {
            return [
                {
                    name: 'service.name',
                    op: '~',
                    value: '^/kernel$|/(kubelet|containerd|crio|docker|k3s|k3s-agent|rke2-server|rke2-agent)\\.service$',
                },
                { name: 'host.name', op: '=', value: this.name },
            ];
        },
    },

    mounted() {
        this.get();
        this.$events.watch(this, this.get, 'refresh');
    },

    watch: {
        id() {
            this.node = null;
            this.get();
        },
    },

    methods: {
        get() {
            this.loading = true;
            this.$api.getNode(this.id, (data, error) => {
                this.loading = false;
                if (error) {
                    this.error = error;
                    return;
                }
                this.node = data;
            });
        },
    },
};
</script>

<style scoped>
.logs-header {
    padding: 4px 8px;
    background-color: var(--background-color-hi);
    border-radius: 4px;
}
</style>
