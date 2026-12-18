<template>
    <div>
        <div v-for="p in items" class="pattern" @click="pattern = p">
            <div class="sample">{{ p.sample }}</div>
            <div class="line">
                <v-sparkline v-if="p.messages" :value="p.messages" smooth height="30" fill :color="p.color" padding="4" />
            </div>
            <div class="percent">{{ p.percent }}</div>
        </div>
        <LogPattern v-if="pattern" v-model="pattern" :messages="messages" @filter="filter" />
    </div>
</template>

<script>
import { palette } from '../utils/colors';
import LogPattern from '@/components/LogPattern.vue';

export default {
    props: {
        patterns: Array,
        messages: Boolean,
    },

    components: { LogPattern },

    data() {
        return {
            pattern: null,
        };
    },

    computed: {
        items() {
            const total = this.patterns.reduce((t, p) => t + p.sum, 0);
            return this.patterns.map((p) => {
                const percent = (p.sum * 100) / total;
                const newline = p.sample.indexOf('\n');
                let messages = null;
                if (p.chart && p.chart.series && p.chart.series[0]) {
                    messages = p.chart.series[0].data.map((v) => (v === null ? 0 : v));
                }
                return {
                    ...p,
                    color: palette.get(p.color),
                    multiline: newline > 0 ? newline : 0,
                    messages: messages,
                    percent: (percent < 1 ? '<1' : Math.trunc(percent)) + '%',
                };
            });
        },
    },

    methods: {
        filter(...args) {
            this.pattern = null;
            this.$emit('filter', ...args);
        },
    },
};
</script>

<style scoped>
.pattern {
    display: flex;
    align-items: flex-end;
    margin-bottom: 8px;
    cursor: pointer;
    background-color: var(--background-color-hi);
    padding: 4px 8px;
    border-radius: 2px;
    filter: brightness(var(--brightness));
}
.pattern .sample {
    font-size: 0.8rem;
    flex-grow: 1;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    max-height: 4.5rem;
}
.pattern .line {
    flex-grow: 0;
    flex-basis: 30%;
    max-width: 30%;
    flex-shrink: 0;
}
.pattern .percent {
    flex-grow: 0;
    flex-basis: 2rem;
    max-width: 2rem;
    flex-shrink: 0;
    font-size: 0.75rem;
    text-align: right;
}
.pattern .percent:deep(span) {
    font-size: 0.65rem;
}
</style>
