<template>
    <div style="max-width: 800px">
        <h2 class="text-h5 mt-10 mb-5">Status</h2>
        <v-alert v-if="error" color="red" icon="mdi-alert-octagon-outline" outlined text>
            {{ error }}
        </v-alert>
        <div v-if="status">
            <div class="d-flex flex-nowrap">
                <Led :status="status.prometheus.status" />
                <div>
                    <span class="font-weight-medium">prometheus</span>:
                    <template v-if="status.prometheus.error">
                        {{ status.prometheus.error }}
                    </template>
                    <template v-else>
                        {{ status.prometheus.message }}
                    </template>
                    <router-link v-if="status.prometheus.action === 'configure'" :to="{ params: { tab: 'data_sources' } }">configure</router-link>
                </div>
            </div>

            <div class="d-flex align-center mt-2">
                <Led :status="status.node_agent.status" />
                <span class="font-weight-medium">coroot-node-agent</span>:
                <span class="ml-1 mr-2">
                    <template v-if="status.node_agent.status === 'unknown'"> unknown </template>
                    <template v-else>
                        <template v-if="status.node_agent.nodes"> {{ $pluralize('node', status.node_agent.nodes, true) }} found </template>
                        <template v-else>
                            <template v-if="loading">checking...</template>
                            <template v-else>no agent installed</template>
                        </template>
                    </template>
                </span>
                <AgentInstallation color="primary" small>Install</AgentInstallation>
            </div>

            <div v-if="status.kube_state_metrics" class="d-flex align-center mt-2">
                <Led :status="status.kube_state_metrics.status" />
                <span class="font-weight-medium">kube-state-metrics</span>:
                <template v-if="status.kube_state_metrics.status === 'ok'">
                    {{ $pluralize('application', status.kube_state_metrics.applications, true) }} found
                </template>
                <template v-else>
                    <template v-if="loading">checking...</template>
                    <template v-else>no kube-state-metrics installed</template>
                </template>
            </div>

            <div v-for="c in status.clouds" :key="c.id" class="d-flex align-center mt-2">
                <Led :status="c.status" />
                <span class="font-weight-medium">{{ c.name }}</span
                >:
                <span class="ml-1 mr-2">{{ c.message }}</span>
                <router-link :to="{ params: { tab: 'clouds' } }">{{ c.status === 'ok' ? 'details' : 'configure' }}</router-link>
            </div>
        </div>
    </div>
</template>

<script>
import Led from '../components/Led.vue';
import AgentInstallation from './AgentInstallation.vue';

export default {
    props: {
        projectId: String,
    },

    components: { Led, AgentInstallation },

    data() {
        return {
            status: null,
            error: null,
            loading: false,
        };
    },

    mounted() {
        this.get();
    },

    watch: {
        projectId() {
            this.status = null;
            this.get();
        },
    },

    methods: {
        get() {
            if (!this.projectId) {
                return;
            }
            this.loading = true;
            this.$api.getStatus((data, error) => {
                setTimeout(() => {
                    this.loading = false;
                }, 500);
                if (error) {
                    this.error = error;
                    this.status = null;
                    return;
                }
                this.status = data;
                if (this.status.error) {
                    this.error = this.status.error;
                    this.status = null;
                }
            });
        },
    },
};
</script>

<style scoped>
.muted {
    color: grey;
}
</style>
