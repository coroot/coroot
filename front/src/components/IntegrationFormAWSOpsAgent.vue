<template>
    <div>
        <div class="subtitle-1">To create a webhook in your <b>AWS Ops Agent</b> Agent Space:</div>
        <ol class="mb-4 caption">
            <li>Open the <b>AWS Ops Agent</b> console and select your <b>Agent Space</b></li>
            <li>Go to the <b>Capabilities</b> tab and find the <b>Agent Space Webhook</b> table</li>
            <li>Choose <b>Add webhook</b> and select the authentication type: <b>HMAC</b> or <b>API key</b></li>
            <li>Copy the generated secret (it is shown only once) and the webhook URL, and paste them below</li>
        </ol>

        <div class="subtitle-1">Agents</div>
        <div class="caption mb-2">
            Each agent is a webhook of an Agent Space. Notifications are routed to an agent by name in the application category settings. The default
            agent is used unless a category specifies another one.
        </div>
        <div v-for="(a, i) in form.agents" :key="i" class="agent mb-2">
            <div class="d-flex align-center mb-2" style="gap: 8px">
                <v-text-field
                    v-model="a.name"
                    label="agent name"
                    outlined
                    dense
                    hide-details
                    single-line
                    :rules="[$validators.notEmpty]"
                    class="name"
                />
                <v-text-field
                    v-model="a.webhook_url"
                    label="webhook url"
                    outlined
                    dense
                    hide-details
                    single-line
                    :rules="[$validators.notEmpty, $validators.isUrl]"
                />
                <!-- eslint-disable-next-line vue/no-mutating-props -->
                <v-btn @click="form.agents.splice(i, 1)" icon small>
                    <v-icon small>mdi-trash-can-outline</v-icon>
                </v-btn>
            </div>
            <div class="d-flex align-center" style="gap: 8px">
                <v-select v-model="a.auth_type" :items="authTypes" outlined dense hide-details :menu-props="{ offsetY: true }" class="name" />
                <v-text-field
                    v-model="a.secret"
                    :label="a.auth_type === 'apiKey' ? 'api key' : 'signing secret'"
                    type="password"
                    outlined
                    dense
                    hide-details
                    single-line
                    :rules="[$validators.notEmpty]"
                />
                <div class="spacer" />
            </div>
        </div>
        <div v-if="!hasAgents" class="caption grey--text mb-2">No agents configured. Saving now will remove the integration.</div>
        <v-btn color="primary" small @click="addAgent">Add agent</v-btn>

        <template v-if="hasAgents">
            <div class="subtitle-1 mt-5">Default agent</div>
            <!-- eslint-disable vue/no-mutating-props -->
            <v-select
                v-model="form.default_agent"
                :items="agentNames"
                outlined
                dense
                :menu-props="{ offsetY: true }"
                :rules="[$validators.notEmpty, isConfiguredAgent]"
            />
            <!-- eslint-enable vue/no-mutating-props -->
        </template>

        <div class="subtitle-1" :class="{ 'mt-5': !hasAgents }">Notify of</div>
        <!-- eslint-disable-next-line vue/no-mutating-props -->
        <v-checkbox v-model="form.incidents" label="Incidents" dense hide-details />
        <v-checkbox :value="false" disabled label="Deployments (unavailable for AWS Ops Agent integrations)" dense hide-details />
        <!-- eslint-disable-next-line vue/no-mutating-props -->
        <v-checkbox v-model="form.alerts" label="Alerts" dense hide-details />
    </div>
</template>

<script>
export default {
    props: {
        form: Object,
    },

    data() {
        return {
            authTypes: [
                { text: 'HMAC', value: 'hmac' },
                { text: 'API key', value: 'apiKey' },
            ],
        };
    },

    computed: {
        hasAgents() {
            return !!(this.form.agents && this.form.agents.length);
        },
        agentNames() {
            return (this.form.agents || []).map((a) => a.name).filter((n) => !!n);
        },
    },

    methods: {
        isConfiguredAgent(v) {
            return this.agentNames.includes(v) || 'must be one of the configured agents';
        },
        addAgent() {
            if (!this.form.agents) {
                // eslint-disable-next-line vue/no-mutating-props
                this.$set(this.form, 'agents', []);
            }
            // eslint-disable-next-line vue/no-mutating-props
            this.form.agents.push({ name: '', webhook_url: '', auth_type: 'hmac', secret: '' });
        },
    },
};
</script>

<style scoped>
.agent {
    border: 1px solid var(--border-color, rgba(128, 128, 128, 0.3));
    border-radius: 4px;
    padding: 8px;
}
.name {
    max-width: 30%;
}
.spacer {
    width: 28px;
    flex-shrink: 0;
}
</style>
